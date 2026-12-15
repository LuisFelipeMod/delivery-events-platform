# Rastreamento de entregas em Go

O `tracking-service` acompanha a entrega de cada pedido do Brewdrop. Uma mensagem repetida conserva a decisão original, inclusive se a entrega foi rejeitada por chegar cedo demais. A [spec](../../docs/specs/tracking-service.md) descreve os contratos e os critérios de aceite.

## Demonstração local

Para testar os três serviços sem usar o terminal a cada ação, siga o [roteiro no navegador](../../README.md#testar-pelo-navegador). O simulador web usa uma porta separada da API de leitura. O Compose habilita essa porta apenas no ambiente local. Para executar o binário diretamente, defina `TRACKING_DEMO_ADDR=127.0.0.1:8082` somente em um ambiente de demonstração.

Cada ação recebe um identificador temporário no cabeçalho Kafka. O simulador aguarda por até 12 segundos a confirmação do consumidor na mesma instância. O código HTTP 202 indica publicação sem confirmação do processamento. A interface continua consultando o histórico. Consulte o [contrato do simulador](../../docs/specs/tracking-service.md#local-web-simulator) para os detalhes.

Na raiz do repositório, com Docker Compose, Bash, curl e jq disponíveis, execute os comandos abaixo.

```bash
docker compose up --build -d
./scripts/e2e-local.sh
```

O script cria um pedido, repete a chamada com a mesma chave de idempotência e aguarda a aceitação da expedição. O simulador publica os eventos seguintes no Kafka e verifica os IDs devolvidos pela API de tracking.

| Evento | Decisão | Estado após a decisão |
| --- | --- | --- |
| E1 · pedido recebido via SQS | Aplicar | `received` |
| E2 · confirmação de entrega antecipada | Rejeitar | `received` |
| E3 · saída | Aplicar | `out_for_delivery` |
| Repetição de E2 | Manter a rejeição | `out_for_delivery` |
| E4 · nova confirmação | Aplicar | `delivered` |

O histórico público contém E1, E3 e E4. Use o ID impresso pelo script para ler o resultado.

```bash
read -r -p 'ID do pedido: ' ORDER_ID
curl -fsS "http://localhost:8081/tracking/$ORDER_ID" | jq
```

A API retorna `400` para UUID inválido, `404` até o primeiro evento aceito e `503` quando o banco está inacessível. `GET /health` indica que o processo está ativo. O simulador aguarda cada estado anterior e tem limite de 60 segundos. Para avançar um pedido novo criado na interface web, execute `docker compose exec -T tracking-service /simulate "$ORDER_ID"`. A opção `-exercise` inclui a rejeição e a repetição.

## Como uma mensagem vira histórico

1. O SNS entrega cópias independentes de `order.created` às filas de expedição e rastreamento. O [adaptador](internal/transport/queue.go) valida a mensagem e publica só quatro campos no tópico `tracking-events`. A chave é o UUID do pedido. Somente a confirmação do Kafka permite remover a mensagem da SQS.
2. O [consumidor](internal/transport/kafka.go) processa um registro por vez. Uma mensagem malformada gera um diagnóstico em `tracking-events-dlq` com tópico, partição, offset e motivo. O corpo original fica fora do diagnóstico.
3. O [repositório PostgreSQL](internal/store/postgres.go) serializa por ID de evento e, para eventos novos, por pedido. A [entrega](internal/tracking/delivery.go) verifica repetições e conflitos antes da [regra de transição](internal/tracking/transition.go). A decisão e, quando aplicável, o status e o número de sequência ficam na mesma linha. O histórico é lido em ordem de aplicação, mesmo quando os horários chegam invertidos.
4. O consumidor confirma o offset após o commit do banco ou a publicação do diagnóstico. Se falhar, descarta o lote em memória e volta ao grupo com espera progressiva. A versão local privilegia simplicidade. Uma falha persistente atrasa também as outras partições atribuídas à mesma instância.

## Como observar uma recuperação

Abra o [painel do Grafana](http://localhost:3000/d/brew-tracking) e acompanhe os contadores por etapa e a latência p95. O Prometheus coleta [as métricas](http://localhost:8081/metrics) a cada cinco segundos. Os contadores representam tentativas desde o início do processo. Use o `traceId` do log de consumo no [Jaeger](http://localhost:16686) para localizar a publicação e o consumo da mesma mensagem.

Para simular uma interrupção curta em uma instância local de demonstração, execute o bloco abaixo. O script liga o Kafka de volta ao sair. O pedido pode esperar o prazo de visibilidade da SQS de 30 segundos antes da nova tentativa.

```bash
(
  set -eu
  docker compose stop kafka
  trap 'docker compose start kafka' EXIT
  ORDER_ID=$(curl -fsS http://localhost:3001/orders \
    -H 'content-type: application/json' \
    -H "idempotency-key: recovery-$(date +%s)-$RANDOM" \
    -d '{"customerName":"Demo","address":"Balcão","items":[{"sku":"ESP","name":"Espresso","quantity":1}]}' | jq -er .id)
  echo "$ORDER_ID"
  for attempt in {1..25}; do
    if docker compose logs --since 1m tracking-service | grep -F "$ORDER_ID" | grep -q 'Kafka publish failed'; then
      break
    fi
    sleep 1
  done
  docker compose start kafka
  trap - EXIT
  docker compose exec -T tracking-service /simulate -exercise "$ORDER_ID"
)
```

Procure o mesmo `eventId` em `docker compose logs tracking-service` com falha na etapa `bridge` e publicação posterior. O painel deve mostrar a falha e novos eventos aplicados. Se o broker ficar indisponível até o redrive, inspecione `tracking-orders-dlq` no LocalStack.

## Testes

Com Go 1.26 ou superior, execute em `services/tracking-service`.

```bash
go vet ./...
go test -race -count=1 ./...
```

Os testes de domínio, simulador, HTTP, observabilidade e adaptadores rodam sem serviços externos. A CI também fornece PostgreSQL e Kafka. Para reproduzir a suíte completa, use um banco de testes com permissão para criar schemas e um broker de testes com criação automática de tópicos.

```bash
TRACKING_TEST_DATABASE_URL=postgres://tracking:tracking@localhost:5432/tracking_test \
TRACKING_TEST_BROKER=localhost:9092 \
go test -race -v -count=1 ./...
```

O [teste de recuperação](internal/transport/recovery_test.go) usa um tópico exclusivo e um grupo novo. Ele grava o primeiro evento, simula a falha da confirmação e fecha o consumidor. Ao voltar com o mesmo grupo, o consumidor reconhece a duplicata no offset 0 e aplica o offset 1 uma vez. Esses testes usam dependências descartáveis. O broker do Compose é interno à rede dos contêineres.

## Configuração

| Variável | Uso |
| --- | --- |
| `DATABASE_URL` | Conexão com o banco próprio do tracking. A migração é executada na inicialização. |
| `SQS_QUEUE_URL` | Fila exclusiva `tracking-orders`. O SDK usa região, endpoint e credenciais do ambiente. |
| `KAFKA_BROKERS` | Endereços separados por vírgula. O Compose usa `kafka:9092`. |
| `KAFKA_GROUP` | Grupo de consumo, padrão `tracking-v1`. |
| `TRACKING_DEMO_ADDR` | Porta opcional do simulador local, desativada por padrão. A confirmação em memória exige uma única réplica. |
| `TRACKING_ADDR` | Endereço HTTP, padrão `:8081`. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Exportação opcional de traces por OTLP/HTTP. O Compose usa o Jaeger. |
