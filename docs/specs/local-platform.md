# Spec: local platform

## Purpose

Run orders, fulfillment, tracking, their data stores, messaging and observability tools on one machine.

## Compose services

| Service | Image / build | Host port |
| --- | --- | --- |
| `postgres` | `postgres:16-alpine` | 5432 |
| `localstack` | `localstack/localstack:4.14.0` | 4566 |
| `localstack-init` | `amazon/aws-cli:2.27.49` plus `scripts/init-localstack.sh` | none |
| `orders-service` | `services/orders-service` Dockerfile | 3001 |
| `fulfillment-service` | `services/fulfillment-service` Dockerfile | 8000 |
| `tracking-db-init` | PostgreSQL client creates the tracking role and database | none |
| `tracking-service` | Go API, SQS adapter and Kafka consumer | 8081 |
| Local simulator | Separate listener inside tracking, proxied by web | 8082 (loopback) |
| `kafka` | Apache Kafka in single-node KRaft mode | internal 9092 |
| `prometheus` | Metrics scraped from tracking | 9090 |
| `grafana` | Provisioned tracking dashboard | 3000 |
| `jaeger` | Trace viewer | 16686 |
| `web` | `web` Dockerfile | 8080 |

`orders-service` starts after Postgres is healthy and `localstack-init` has exited 0. `fulfillment-service` starts after init exits 0. The local web UI and simulator ports bind to loopback. Open the UI at `http://localhost:8080`.

Local names, fixed by the init script:

- SNS topic `order-created` → `arn:aws:sns:us-east-1:000000000000:order-created`
- SQS queue `order-created`, visibility timeout 30, redrive `maxReceiveCount` 5 to `order-created-dlq`
- Independent tracking queue `tracking-orders`, visibility timeout 30, redrive `maxReceiveCount` 5 to `tracking-orders-dlq`
- Queue policy allows `sns.amazonaws.com` to `sqs:SendMessage` only from that topic
- Subscription with raw message delivery off
- DynamoDB table `fulfillments`, hash key `orderId`, on-demand billing

The fulfillment task uses this queue URL, which resolves inside the Compose network:

`http://localstack:4566/000000000000/order-created`

LocalStack's `get-queue-url` prints a `localhost.localstack.cloud` host instead. That host is for the host machine. The URL above is the one the consumer uses, and LocalStack 4.14 accepts it from another container.

Dummy credentials are `AWS_ACCESS_KEY_ID=test` and `AWS_SECRET_ACCESS_KEY=test`.

## Init script

`scripts/init-localstack.sh` waits until `sns list-topics` succeeds, then creates both subscriptions and the fulfillment table idempotently. Tracking starts after both initialization jobs finish and Kafka is healthy. Its migration runs on startup.

## End-to-end check

`scripts/e2e-local.sh` waits for all three health endpoints, `POST`s an order with an idempotency key, checks the replay returns the same id, reads the order back, and polls `GET /fulfillments/{id}` until `status` is `accepted` and `itemCount` is 2. It runs the tracking simulator with `-exercise` and checks the final status, event IDs and three history entries.

## Out of scope

Compose is the local dependency set. It is not the production topology. Production resource names are prefixed in Terraform (`delivery-dev-...`). The applications read names from the environment, so the two naming schemes do not meet in code.
