# Architecture

Brewdrop publishes an order once per successful request and can retry with the original event ID. In Compose, SNS fans out to two independent queues. Fulfillment records order acceptance. Tracking records the delivery lifecycle.

```mermaid
flowchart LR
  web["Web<br/>React"]
  orders["orders-service<br/>Fastify"]
  pg[("PostgreSQL")]
  topic["SNS topic<br/>order-created"]
  queue["SQS queue"]
  dlq["SQS DLQ"]
  fulfill["fulfillment-service<br/>FastAPI"]
  ddb[("DynamoDB<br/>fulfillments")]

  web -->|POST /orders| orders
  web -->|GET /fulfillments/id| fulfill
  web -->|GET /tracking/id| consumer
  web -->|POST /demo| simulator
  orders --> pg
  orders -->|order.created| topic
  topic --> queue
  queue -->|maxReceiveCount 5| dlq
  queue --> fulfill
  fulfill --> ddb
  topic --> tq["SQS · tracking-orders"]
  tq --> bridge["Go · SQS adapter"]
  bridge --> kafka["Kafka · tracking-events"]
  simulator["Simulator"] --> kafka
  kafka --> consumer["Go · tracking"]
  consumer --> trackingDB[("PostgreSQL · tracking")]
  consumer -->|invalid| bad["Kafka DLQ"]
```

```mermaid
sequenceDiagram
  participant Client
  participant Orders as orders-service
  participant DB as PostgreSQL
  participant SNS
  participant SQS
  participant Fulfill as fulfillment-service
  participant DDB as DynamoDB

  Client->>Orders: POST /orders
  Orders->>DB: INSERT order
  Orders->>SNS: Publish order.created
  SNS->>SQS: Deliver notification
  Orders-->>Client: 201 order
  Fulfill->>SQS: ReceiveMessage
  Fulfill->>DDB: PutItem if orderId is new
  Fulfill->>SQS: DeleteMessage
  Client->>Fulfill: GET /fulfillments/{id}
  Fulfill-->>Client: status accepted
```

If SNS publish fails, the order row stays and the API returns 503. The same `Idempotency-Key` publishes the original event id. If the consumer fails, the message stays invisible until the visibility timeout and is then retried. After five receives it lands on the DLQ. A duplicate event for an order that is already accepted is deleted and does not change the DynamoDB item.

The [tracking flow](specs/tracking-service.md) runs in Compose. The adapter and consumer share one Go process. The adapter sends only the projected event to Kafka. The simulator publishes dispatch and completion with the same order key. A consumer transaction locks the event ID, then the order for a new ID. The latest applied sequence supplies current status. Commit the Kafka offset only after the database or the malformed-record DLQ acknowledges the write.

The [demo](../services/tracking-service/README.md) includes a replay and an outage exercise. The React page polls fulfillment and tracking independently. In Compose, Nginx proxies the read API and a separate loopback-published Go simulator. The simulator sends a record with a correlation header, then waits for the local consumer to confirm its offset commit. The per-request confirmation channel is in memory and requires one tracking replica. A timeout leaves the action unconfirmed. The browser always renders persisted tracking history.

Production targets are RDS PostgreSQL, the real SNS/SQS/DynamoDB resources, ECR, and EKS. Those are declared in Terraform and are not created by the Helm chart. Locally, Compose replaces RDS with Postgres and the AWS APIs with LocalStack. Resource names differ; both services read them from the environment.

Kubernetes runs the two processes. IRSA roles in Terraform match the service account names `orders` and `fulfillment` in the `delivery` namespace.
