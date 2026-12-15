# Spec: web

## Purpose

A bilingual page to create orders, observe independent fulfillment and tracking progress, and exercise the local Kafka pipeline.

## Behavior

- The header offers a keyboard-accessible language switch for English (en-US) and Brazilian Portuguese (pt-BR). Use the first supported language in the browser's preference list, including regional variants. Fall back to en-US.
- A manual choice overrides detection and is saved locally when storage is available. Switching languages updates the page language, menu, validation, order summaries and statuses without clearing the form or restarting polling. Keep SKUs, API item names and user-entered text unchanged.
- Fields: customer name, address, one or more drinks, optional notes.
- The drink menu is fixed in the page: Espresso (`ESP`), Latte (`LAT`), Cold Brew (`CLD`), Masala Chai (`CHA`), Sparkling Water (`SPW`), Orange Juice (`OJ`). Quantity is an integer from 1 to 50.
- Submit sends `POST /orders` with a new UUID `Idempotency-Key`.
- The page lists orders placed in this browser session and polls `GET /fulfillments/{id}` every 2 seconds while any row is waiting. `404` means still waiting. `status: accepted` stops the wait for that row.
- API bases come from `VITE_ORDERS_API_URL` and `VITE_FULFILLMENT_API_URL`. When they are unset, the Vite dev server proxies `/orders-api` and `/fulfillment-api` to ports 3001 and 8000. The Compose image bakes `http://localhost:3001` and `http://localhost:8000` so the browser talks to the published ports.

- The local demo polls tracking independently every two seconds until delivered. A missing record means waiting. Preserve the last successful data on an outage and retry. Show the creation time, fulfillment acceptance, tracking changes, IDs and event times without assuming which consumer ran first.
- For each tracked order, enable dispatch from received, delivery from out_for_delivery and diagnostic actions for replay, out-of-order delivery or regression, and malformed records. Wait for the actual consumer result and show the source partition and offset. Never advance the timeline optimistically.
- Check Orders, Fulfillment and Tracking via their health endpoints. Check Kafka and PostgreSQL via the demo probes. Distinguish an unavailable probe from a failed check. Link to the local Grafana dashboard, Jaeger search and Prometheus.
- Compose builds with `VITE_DEMO_ENABLED=true`. Vite dev enables the demo by default unless explicitly disabled. Other builds default to the original order and fulfillment view. The local proxies use `/tracking-api` and `/demo` on the same origin.

## Out of scope

No accounts, persistence of the on-screen list or browsing other sessions.

## Acceptance

`npm test`, `npm run typecheck` and `npm run build` succeed. There is no browser test in CI.
