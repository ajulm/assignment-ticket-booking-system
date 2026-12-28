# System Design

How the system works today. The production design for global users, 99.99% availability and 50,000 concurrent users is in the [scaling page](Scaling.md).

See also: [ERD](ERD.md) · [API](API.md) · [ADRs](adr/README.md)

## 1. Services

```mermaid
flowchart LR
  Browser -->|HTTP| Web[frontend: nginx]
  Web -->|"/api"| API[api]
  API -->|bookings, ticket list once per second| DB[(Postgres 17)]
  Worker[worker] -->|refunds, stuck payments| DB
  API -.->|charge| Pay[Simulated payment]
  Worker -.->|refund| Pay
  Migrate[migrate] -->|schema and seed, runs once| DB
```

`api`, `worker` and `migrate` are three programs in one Docker image. The API and the worker keep no state that others need, so several of each can run at once.

## 2. Code structure

```
backend/
├── cmd/
│   ├── api/          HTTP server, graceful shutdown
│   ├── worker/       runs every second: settle stuck payments, deliver refunds
│   └── migrate/      applies migrations, then exits
├── internal/
│   ├── ticket/       ticket states, row locks, ticket list with cache
│   ├── booking/      reserve, pay, cancel, settle
│   ├── outbox/       saves and delivers refund events
│   ├── payment/      simulated payment provider
│   ├── database/     connection and migrations
│   ├── config/       environment variables
│   ├── server/       routes and HTTP timeouts
│   ├── web/          JSON responses and errors
│   └── testdb/       creates the test database
├── loadtest/         measures p50 and p95
└── test/             API and race tests
```

Rules:

- Code is grouped by feature, not by layer.
- `booking` uses `ticket`, `payment` and `outbox`. None of them imports `booking`, so there are no import cycles.
- A booking request passes through handler (HTTP), service (steps and transactions) and store (queries).
- `booking/service.go` opens each transaction and passes it to `ticket` and `outbox`, so a booking, its tickets and a refund event change together or not at all.
- Ticket status is written only in `ticket/store.go`.

## 3. Statuses

**Ticket.** Changes go through a state machine ([ADR 0004](adr/0004-ticket-state-machine.md)).

| From | Event | To | When |
| --- | --- | --- | --- |
| `available` | `hold` | `held` | A buyer reserves it |
| `held` | `confirm` | `sold` | The payment succeeded |
| `held` | `release` | `available` | Payment failed, the buyer cancelled, or the booking lost other tickets |
| `held` | `expire` | `available` | The hold ran out |

**Booking.** Every change happens under a lock on the booking row.

```mermaid
stateDiagram-v2
  [*] --> pending: reserve
  pending --> paying: pay
  pending --> cancelled: cancel
  pending --> expired: hold ran out
  paying --> confirmed: paid
  paying --> declined: declined or no answer
  paying --> expired: tickets lost or server died
```

## 4. Booking flow

```mermaid
sequenceDiagram
  participant B as Buyer
  participant A as API
  participant D as Postgres
  participant P as Payment

  B->>A: POST /api/bookings
  rect rgb(235, 242, 250)
    Note over A,D: Transaction 1: reserve
    A->>D: insert booking, once per idempotency key
    A->>D: lock free tickets, skipping locked ones
    A->>D: set them to held for 60 s
  end
  A-->>B: 201, expiresInSeconds: 60

  B->>A: POST /api/bookings/{id}/pay
  rect rgb(235, 242, 250)
    Note over A,D: Transaction 2: start payment
    A->>D: lock booking and tickets
    A->>D: set to paying, hold for 30 s more
  end
  A->>P: charge, no transaction open
  P-->>A: accepted
  rect rgb(235, 242, 250)
    Note over A,D: Transaction 3: finalize
    A->>D: tickets sold, booking confirmed
  end
  A-->>B: 200, confirmed
```

Time limits, all constants in `booking/service.go`:

| Limit | Value | Reason |
| --- | --- | --- |
| Hold | 60 s | Time to pay. The UI is meant to show 62 s |
| Hold once payment starts | 30 s | Must be longer than charge and finalize together |
| Charge | 10 s | After that, the outcome counts as unknown |
| Finalize | 5 s | |

Once a booking is `paying`, the work no longer depends on the buyer's connection. If they close the tab, the payment is still completed and recorded.

## 5. Expired holds

Nothing runs at the moment a hold ends. The row still says `held`, but every query treats a hold with a past deadline as free:

- The next buyer who needs the ticket takes it: `expire`, then `hold`, in one transaction.
- Reading or paying for the old booking settles it as `expired`.
- The worker settles bookings that are stuck in `paying`, because those may need a refund.

A payment that finishes late is still confirmed if the booking owns all its tickets. If not, the buyer is refunded.

All of these checks use the database clock, never the clock of an API server.

## 6. Ticket list cache

`GET /api/tickets` is the only cached request ([ADR 0008](adr/0008-in-memory-ticket-list-cache.md)).

1. Return the list from memory if it is less than a second old.
2. Otherwise, one request per server queries Postgres and keeps the result for one second. Requests that arrive meanwhile wait for that result.

## 7. Outbox

Refunds are saved in the `outbox` table in the same transaction that settles the booking ([ADR 0009](adr/0009-transactional-outbox-for-refunds.md)). The worker then:

1. claims one due event in a short transaction and moves its next attempt 30 seconds ahead,
2. calls the refund with no transaction open,
3. marks the event as processed, or stores the error and retries later. The wait doubles from 2 seconds up to 5 minutes.

From the tenth failed attempt on, failures are logged as errors.

A refund is requested when:

| Situation | Booking ends as |
| --- | --- |
| Payment succeeded, but tickets were lost | `expired` |
| Payment succeeded after the booking was given up | stays `expired` |
| The payment provider did not answer | `declined` |
| The server died during payment | `expired` |

## 8. Frontend

One page without a router: the booking status decides what is shown. The browser only talks to nginx (Vite in development), which forwards `/api`, so UI and API share one origin and need no CORS.

| File | Job |
| --- | --- |
| `api.ts` | Requests, and telling a refused request from an unknown result |
| `useTickets.ts` | Refreshes the ticket list every 5 seconds while the tab is visible |
| `useBooking.ts` | Reserve, pay, cancel, countdown and recovery |
| `usePurchases.ts` | Lists the buyer's paid bookings under "Your tickets" |

Each tab keeps a random user ID and its current order or booking in `sessionStorage`, and the list of paid bookings too. With real users, that list should come from a `GET /api/bookings` endpoint, so it follows the user to other devices.

**Recovery.** The order and its idempotency key are saved *before* the request is sent:

| Situation | What the UI does |
| --- | --- |
| No answer to Reserve | Locks the quantities. **Try again** sends the same key, **Start over** drops the order |
| Reload before the answer | Sends the same order again if it is less than 60 seconds old, otherwise drops it |
| No answer to Pay or Cancel | Reads the booking and shows what happened |
| Reload with a booking | Reads the booking and continues its countdown |

A timeout or 5xx never counts as "not reserved", because the server may have saved the booking before it failed.
