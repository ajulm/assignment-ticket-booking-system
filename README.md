# Ticket Booking System

A concert ticket booking app. Buyers reserve tickets, have one minute to pay, and can never be sold a ticket that someone else has.

- **Backend:** Go and Postgres
- **Frontend:** React + TypeScript

Full brief: [docs/assignment-brief.pdf](docs/assignment-brief.pdf) · More detail: [docs/](docs/README.md)

**Contents:** [Run](#run) · [API](#api) · [Preventing double-booking](#preventing-double-booking) · [State machines](#state-machines) · [Decisions and trade-offs](#decisions-and-trade-offs) · [Availability, scale and performance](#availability-scale-and-performance) · [Known limits](#known-limits)

## Run

Needs Docker. Ports 3000, 3001 and 5432 must be free.

```sh
cp backend/.env.example backend/.env
docker compose -f infra/docker-compose.yml up -d --build --wait
```

Then open <http://localhost:3000>. To compete with yourself for tickets, open a second **new** tab: every new tab is a new buyer. A duplicated tab stays the same buyer.

This creates 20 VIP, 50 Front Row and 200 General Admission tickets. For local development, tests, settings and resetting the data, see [infra/README.md](infra/README.md).

### Where to look

| Path | Contents |
| --- | --- |
| [backend/internal/ticket/store.go](backend/internal/ticket/store.go) | Row locks that prevent double-booking. **Start here** |
| [backend/internal/ticket/fsm.go](backend/internal/ticket/fsm.go) | Ticket states and allowed changes |
| [backend/internal/booking/service.go](backend/internal/booking/service.go) | Reserve, pay, cancel |
| [backend/internal/outbox/](backend/internal/outbox/) | Refunds that survive a crash |
| [backend/internal/database/migrations/](backend/internal/database/migrations/) | Tables, constraints and indexes |
| [backend/test/](backend/test/) | API and race condition tests |
| [frontend/src/useBooking.ts](frontend/src/useBooking.ts) | Booking flow in the browser, and recovery from lost connections |
| [frontend/e2e/](frontend/e2e/) | Browser tests against the real API |
| [infra/](infra/) | Docker and nginx configuration |

## API

| Request | Purpose |
| --- | --- |
| `GET /api/tickets` | Tiers with price, number available and available tickets |
| `POST /api/bookings` | Reserve tickets for 60 seconds |
| `POST /api/bookings/{id}/pay` | Pay for a reservation |
| `POST /api/bookings/{id}/cancel` | Give a reservation back |
| `GET /api/bookings/{id}` | Read one of the user's own bookings |
| `GET /api/health` | Check that the API is up |

```sh
curl -X POST http://localhost:3001/api/bookings \
  -H 'X-User-Id: alice' -H 'Idempotency-Key: order-1' \
  -d '{"items": [{"tier": "vip", "quantity": 2}, {"tier": "ga", "quantity": 1}]}'

# Use the booking ID from the response. "failure" simulates a declined payment.
curl -X POST http://localhost:3001/api/bookings/BOOKING_ID/pay \
  -H 'X-User-Id: alice' -d '{"simulatePayment": "success"}'
```

Tiers are `vip` ($100), `front_row` ($50) and `ga` ($10). Prices are in US cents.

A reservation returns `expiresInSeconds`, which the UI uses for its countdown. Responses, status codes and countdown rules are in [docs/API.md](docs/API.md).

## Preventing double-booking

Every physical ticket is one database row with one owner. Reserving locks the chosen rows with `SELECT ... FOR UPDATE SKIP LOCKED`, so two buyers can never claim the same ticket, and other buyers take the next free ones instead of waiting.

- **Reserve, then pay:** tickets are held for 60 seconds. No transaction is open while the buyer thinks or pays.
- **Double clicks and retries:** an idempotency key allows one booking per order, and only one request can charge for it.
- **Crashes:** holds expire by themselves, and refunds are saved in the same transaction as the failed booking.

Tests run against real Postgres with Go's race detector, including 100 buyers for 10 tickets. Every race and how it is handled: [docs/Concurrency.md](docs/Concurrency.md).

## State machines

### Ticket

A finite state machine lists every status a ticket can have and every change that is allowed. Anything else, such as releasing a sold ticket, returns an error and rolls back the transaction.

```mermaid
stateDiagram-v2
  [*] --> available
  available --> held: hold
  held --> sold: confirm
  held --> available: release
  held --> available: expire
  sold --> [*]
```

| From | Event | To | When |
| --- | --- | --- | --- |
| `available` | `hold` | `held` | A buyer reserves it |
| `held` | `confirm` | `sold` | The payment succeeded |
| `held` | `release` | `available` | Payment failed, the buyer cancelled, or the booking lost other tickets |
| `held` | `expire` | `available` | The hold ran out |

The rules are one table in [ticket/fsm.go](backend/internal/ticket/fsm.go), using the `looplab/fsm` library. A test covers all 12 combinations of status and event.

The state machine alone does **not** prevent double-booking: two buyers could both read `available` at the same moment. So the ticket row is always locked first, and only then is the change checked and saved.

### Booking

A booking follows the buyer's order from reservation to payment. Its status is a plain column that only changes under a lock on the booking row, so when Pay and Cancel arrive together, exactly one wins.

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

Why it is built this way: [ADR 0004](docs/adr/0004-ticket-state-machine.md).

## Decisions and trade-offs

| Decision | Cost |
| --- | --- |
| Postgres decides every booking, one row per ticket | It carries all booking load |
| Buyers click the tickets they want | A clicked ticket can be taken before Reserve |
| The UI allows one tier per booking | Buying two tiers takes two bookings |
| Reserve and pay are separate | Unpaid tickets are off sale for up to a minute |
| Ticket list cached in memory for one second, no Redis | The list can be a second old; reserving never uses it |
| Refunds go through a transactional outbox | A worker to run |

All decisions with their reasons: [docs/Decisions.md](docs/Decisions.md). Rejected alternatives: [decision records](docs/adr/README.md).

## Availability, scale and performance

How a production version would meet the targets. Details, and which parts are already built: [docs/Scaling.md](docs/Scaling.md).

- **Global users:** a CDN serves the frontend and ticket list. Each event has one home region that handles all its bookings, which favours consistency over availability.
- **99.99% availability:** stateless API servers in at least three zones, a synchronous Postgres standby with automatic failover, and a replica in another region.
- **1,000,000 daily users, 50,000 concurrent:** the cache absorbs reads. A waiting room admits buyers at a rate the database can handle, with PgBouncer and partitioning by event behind it.
- **Booking p95 under 500 ms:** API servers run next to the database, and payment becomes asynchronous. On a laptop with 50 buyers at a time, reserve p95 was 32 to 51 ms. This is a sanity check, not a production load test.

## Known limits

**Not safe for production:** users and payments are mocked, as the brief allows. The API trusts the `X-User-Id` header, and the client chooses whether payment succeeds. What else was left out: [docs/Decisions.md](docs/Decisions.md#known-limits).
