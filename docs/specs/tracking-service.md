# Spec: tracking-service

The [Go service](../../services/tracking-service/README.md) runs in the local Compose stack alongside orders and fulfillment.

## Purpose

Track one delivery per order and expose its current status and ordered history. A customer can follow an order from `received` through `out_for_delivery` to `delivered`. Here, `received` means tracking processed the order creation event. Fulfillment records its own `accepted` status independently.

## Data flow

One Go process hosts the SQS adapter, Kafka consumer and read-only HTTP API.

```mermaid
flowchart LR
  orders[orders-service] -->|order.created| sns[SNS]
  sns --> fq[Fulfillment SQS] --> fulfillment[fulfillment-service] --> dynamo[(DynamoDB)]
  sns --> tq[Tracking SQS]
  subgraph tracking[tracking-service in Go]
    adapter[SQS adapter]
    consumer[Kafka consumer]
    api["GET /tracking/{orderId}"]
  end
  tq --> adapter -->|tracking.received| kafka[Kafka]
  simulator[Local simulator] -->|dispatch and delivery| kafka
  kafka --> consumer --> db[(Tracking PostgreSQL)]
  api -->|read| db
```

- Subscribe a dedicated tracking SQS queue to the existing SNS topic. Each service consumes its own copy of [`order.created`](event-contract.md).
- The adapter validates either the SNS notification envelope or the raw event. It maps `order.id` to `orderId`, preserves `eventId` and `occurredAt`, and publishes `tracking.received`.
- A local script simulates the last two transitions. It waits for the expected predecessor through the read API before each publish, with a bounded timeout. It generates one stable event ID per transition and reuses the same payload on retry.
- Tracking owns a separate database and migrations on the existing Compose PostgreSQL instance. It reads only its own data.

Courier assignment, direct writes through the tracking API and automatic reconciliation of rejected events are out of scope.

## Local web simulator

Only `TRACKING_DEMO_ADDR` enables a separate HTTP listener. The public tracking API remains read-only. The simulator is for a single local tracking instance and only accepts local hostnames. It exposes these endpoints through the web proxy.

- `GET /demo/health` probes Kafka and the tracking PostgreSQL database with a deadline.
- `POST /demo/orders/{orderId}/{action}` requires a same-origin browser request with `X-Brewdrop-Demo: 1`. Only tracked orders qualify. The server constructs the Kafka record itself. It accepts no custom topic or payload.
- `dispatch` and `deliver` require the corresponding predecessor. `replay` repeats the last applied event with its original ID and time. `out-of-order` attempts delivery before dispatch or a regression after dispatch. `invalid` publishes an incomplete payload to exercise the DLQ.
- A per-request Kafka header correlates a result only after the consumer commits its offset. Return the outcome and source coordinates, or 202 for a published event with unconfirmed processing. Invalid input, missing history, wrong state and infrastructure failure produce distinct errors. Never bypass the consumer or mutate the database directly.

## Kafka contract

The adapter and simulator publish to `tracking-events`, keyed by `orderId`. The value is a JSON object with exactly four fields. The [order fixture](fixtures/order.created.json) maps to the following record.

```json
{
  "eventId": "11111111-1111-4111-8111-111111111111",
  "eventType": "tracking.received",
  "orderId": "22222222-2222-4222-8222-222222222222",
  "occurredAt": "2026-01-01T00:00:00.000Z"
}
```

| Field | Rule |
| --- | --- |
| `eventId` | Nonempty string, unique across tracking events and stable on retry. |
| `eventType` | One of the three types in the transition table. |
| `orderId` | UUID string matching the Kafka key. |
| `occurredAt` | UTC timestamp in RFC 3339 format. Preserve the event time in history. |

Keep customer details, notes and order items out of Kafka and tracking storage.

## Transitions and persistence

Apply records in partition order. Keep the transition rules in Go, independent of messaging, HTTP and SQL.

| Current status | Incoming event | Next status |
| --- | --- | --- |
| No tracking record | `tracking.received` | `received` |
| `received` | `tracking.out_for_delivery` | `out_for_delivery` |
| `out_for_delivery` | `tracking.delivered` | `delivered` |

For each well-formed event, serialize changes to the order and enforce database uniqueness on `eventId`. Check identity **before** evaluating the current status.

1. **Replay.** If the same ID and fields already have an outcome, keep that outcome. A replay adds no history entry, even if the order has since advanced.
2. **Conflict.** If the ID already belongs to a different order, type or timestamp, record a conflict. Preserve the original outcome and both orders' states and histories.
3. **Valid transition.** Commit the event identity and outcome, new current status and one history entry in a single PostgreSQL transaction. Keep a per-order sequence for application order.
4. **Invalid transition.** For any other combination, persist the event identity, rejected outcome and reason. Leave status and public history untouched. This includes skipped steps, regressions, repeated states under fresh IDs and any new transition after `delivered`.

An early `tracking.delivered` stays rejected even after `out_for_delivery` arrives. A subsequent valid delivery needs a new event ID. An earlier timestamp alone never reorders history.

Applied rows in `tracking_events` carry a per-order sequence and the resulting status. One ordered query returns the public history and its last status in the same snapshot. Rejections have no sequence. The database records conflicting payload identities in `tracking_conflicts`. The event timestamp is normalized to UTC and preserves nanoseconds.

## Acknowledgements and recovery

| Boundary | Success | Failure |
| --- | --- | --- |
| Tracking SQS to Kafka | Delete the SQS message only after the broker acknowledges publication. | Leave invalid input or failed publishes for SQS retry and redrive to the tracking queue's own DLQ. A lost delete can produce a duplicate Kafka record. |
| Kafka to PostgreSQL | Commit the next offset only after the transaction commits or a replay matches a durable outcome. | Back off and retry transient failures. Never commit past a pending record in the same partition. A crash after the database commit can replay the record. |
| Malformed Kafka record | Publish a diagnostic record to `tracking-events-dlq` with the reason and original topic, partition and offset. Commit the source offset only after the DLQ publish is acknowledged. | On DLQ failure, keep the source offset pending and retry. Use the source coordinates to identify repeat DLQ deliveries. |

Malformed records include invalid JSON, missing or unexpected fields, invalid values, unknown types and key mismatches. A well-formed event with an invalid transition follows the rejection rule above.

## HTTP

### `GET /tracking/{orderId}`

Return `200` with a consistent snapshot of the order and its applied transitions, in sequence order. The current status matches the last entry.

```json
{
  "orderId": "22222222-2222-4222-8222-222222222222",
  "status": "out_for_delivery",
  "history": [
    {
      "eventId": "11111111-1111-4111-8111-111111111111",
      "status": "received",
      "occurredAt": "2026-01-01T00:00:00.000Z"
    },
    {
      "eventId": "33333333-3333-4333-8333-333333333333",
      "status": "out_for_delivery",
      "occurredAt": "2026-01-01T00:05:00.000Z"
    }
  ]
}
```

Return `400` for an invalid UUID, `404` until the first transition is applied and `503` when PostgreSQL is unavailable.

## Observability

Use structured logs with stage, outcome, reason on failure, and `eventId` and `orderId` when available. Log record coordinates for malformed messages. Omit raw bodies and customer data.

Use OpenTelemetry to trace publishing and consumption, count processing attempts by outcome (applied, duplicate, rejected, conflict, dead-lettered, failed) and measure processing latency. Keep order and event IDs out of metric labels. The Grafana demo must show a duplicate and a failure followed by recovery.

## Acceptance criteria

| Scenario | Observable result |
| --- | --- |
| Order creation | Raw and SNS-wrapped versions of the fixture produce the same four-field Kafka value and key. Only one `received` entry appears. |
| Full delivery | Create an order through the existing API. The simulator advances it to `delivered` with exactly three entries in order. The existing fulfillment flow still reaches `accepted`. |
| Duplicate and conflict | An identical replay adds no entry. Changing the type, order or timestamp under the same ID records a conflict and preserves the original outcome. |
| Early delivery | Send delivery before dispatch, then dispatch, then replay the rejected ID. Status stays `out_for_delivery` with two entries. A fresh delivery ID completes the order. |
| Final status | A later dispatch under a new ID records a rejection. Status stays `delivered` with three entries. |
| Kafka outage | Fail the adapter publish. SQS retains the message. Restore Kafka before redrive and verify that retry creates one history entry. |
| Malformed record | Fail the DLQ publish and observe a pending source offset. Restore the DLQ, verify the reason and source coordinates, then process the next valid record in that partition. |
| Database outage | Fail a write before commit. Neither a partial update nor an offset advance is visible. Recovery applies the pending transition once before the next record in the partition. |
| Crash after commit | Stop the consumer between database commit and offset commit. Restart with the same group. Observe redelivery, a duplicate outcome and one history entry for that event. |
| Read API | Verify `400`, `404`, `503` and the `200` snapshot, including application order when timestamps differ from that order. |
| Diagnosis | Locate a rejection by ID in logs and observe duplicate processing and recovery in Grafana. |

Cover the transition table and failure paths with tests that run without LocalStack. Use PostgreSQL integration tests for atomicity and uniqueness. Exercise full delivery and recovery using the [local demo](../../services/tracking-service/README.md).
