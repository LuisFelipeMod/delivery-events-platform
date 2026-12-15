# Agent guide

Brewdrop runs orders, fulfillment and tracking in Compose. Read the matching spec before editing code and update it in the same change when behavior changes.

## Layout

- `services/orders-service` — Node.js, TypeScript, Fastify, PostgreSQL, SNS publish.
- `services/fulfillment-service` — Python, FastAPI, SQS consumer, DynamoDB.
- `services/tracking-service` — Go, Kafka, SQS adapter, PostgreSQL and OpenTelemetry.
- `web` — React page that calls the two HTTP APIs.
- `docs/specs` — the behavior an implementation is supposed to match.
- `infra/terraform` — AWS reference stack. Validate it. Do not apply it from an agent session.
- `deploy/helm/delivery-platform` — Kubernetes manifests for both services.

## Rules

- Keep spec-only tasks limited to documentation and agent guidance. Update the relevant spec before adding another service, shared package or transactional-outbox worker.
- Orders publishes [`order.created`](docs/specs/event-contract.md) through SNS. Fulfillment and the tracking adapter each consume their own SQS queue. Keep `tracking.*` events on Kafka within the tracking flow.
- The fulfillment consumer is idempotent on `order.id`. Delete an SQS message only after a successful write. Leave failed and invalid messages on the queue so the redrive policy can move them to the DLQ.
- Use parameterized SQL. Do not log secrets. Do not commit real AWS credentials. LocalStack credentials in Compose are the dummy pair `test` / `test`.
- TypeScript is strict ESM. Import local modules with a `.js` suffix. Python 3.12 code uses type hints.
- New behavior needs a test that does not require LocalStack. Orders tests use Fastify `inject`. Fulfillment tests use pytest and moto. The Compose script `scripts/e2e-local.sh` covers the cross-service path.
- Do not run `terraform apply`. CI runs `terraform fmt -check` and `terraform validate` only.

## Tracking implementation guidance

- Read [the tracking spec](docs/specs/tracking-service.md) and [the source event contract](docs/specs/event-contract.md). Keep transitions in pure Go and cover them with table-driven tests. Use a local simulator for dispatch and delivery.
- Use a separate database on the Compose PostgreSQL instance. Deduplicate by `eventId` before validating transitions. Persist rejections so replays cannot turn them into accepted events.
- Delete tracking SQS messages only after Kafka acknowledges publication. Commit Kafka offsets only after a durable processing outcome or confirmed publication to the Kafka DLQ for malformed records. Never skip a pending offset.
- During review, check the crash window between the database commit and offset commit against the acceptance criteria.

## Checks

```bash
cd services/orders-service && npm run lint && npm test && npm run typecheck
cd services/fulfillment-service && ruff check src tests && pytest
cd services/tracking-service && go vet ./... && go test -race ./...
cd web && npm run typecheck && npm run build
cd infra/terraform && terraform fmt -check -recursive && terraform validate
helm lint deploy/helm/delivery-platform
```

Tracking integration tests use a disposable `TRACKING_TEST_DATABASE_URL` and `TRACKING_TEST_BROKER`. See [the demo](services/tracking-service/README.md) for recovery checks.

Orders integration tests run when `DATABASE_URL` is set. CI provides PostgreSQL. Without it, those tests are skipped and the in-memory API tests still run.
