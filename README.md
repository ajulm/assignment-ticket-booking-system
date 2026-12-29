# Ticket Booking System

A concert ticket booking app. Buyers reserve tickets, have one minute to pay, and can never be sold a ticket that someone else has.

- **Backend:** Go and Postgres. The brief allows Node.js or Go. Go fits many buyers acting at once, and its race detector checks the tests ([ADR 0002](docs/adr/0002-go-with-standard-library-http.md))
- **Frontend:** React + TypeScript

More detail: [docs/](docs/README.md)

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

Every physical ticket is one database row with one owner. Reserving locks the ticket rows, and **those locks decide who wins:**

```sql
SELECT * FROM tickets
WHERE tier_id = $1
  AND (status = 'available' OR (status = 'held' AND hold_expires_at < now()))
ORDER BY id LIMIT $2
FOR UPDATE SKIP LOCKED
```

`FOR UPDATE` locks the chosen rows, so no other buyer can claim them. `SKIP LOCKED` lets other buyers take the next free tickets instead of waiting. If there are too few, the whole order is rolled back.

Tickets the buyer clicked are locked by the same query with `AND id IN (...)`. If one of them is missing from the result, someone else has it or is just claiming it, and the whole order is refused.

Postgres also stores who got each ticket. The ticket row points to a booking, and the booking names the buyer: `tickets.booking_id` → `bookings.user_id`. A sold ticket keeps its booking for good; a released one is cleared. The cached ticket list holds no ownership data, so losing it loses nothing.

A booking uses three short transactions. None is open while the buyer thinks or pays:

1. **Reserve:** save the booking and hold its tickets for 60 seconds.
2. **Start payment:** check that the booking still owns every ticket, then extend the hold by 30 seconds. Then charge, outside any transaction.
3. **Finalize:** turn the hold into a sale, or release the tickets.

| Situation | What happens |
| --- | --- |
| Two buyers want the last ticket | One locks it, the other gets 409 |
| Double click or network retry when reserving | A unique constraint on user and idempotency key allows one booking; both get the same one |
| Double click on Pay | Only the request that changes the booking to `paying` charges |
| Cancel and Pay at the same time | Both lock the booking first, so exactly one wins |
| Many buyers click the same ticket | One gets it, the others get 409 `ticket_taken` |
| One tier of an order is sold out | Nothing is reserved |
| Buyer closes the tab while paying | The payment is still completed and recorded |
| Payment provider does not answer | Tickets are released and a refund is requested, since the buyer may have been charged |
| Server dies during payment | The hold runs out, and the worker requests a refund |

**How this was checked:** tests run against real Postgres with Go's race detector. They include 100 buyers for 10 tickets, 50 buyers who click the same ticket, 20 simultaneous payments for one booking, and paying at the moment a hold expires. Removing the ticket lock, the booking lock or the ownership check makes tests fail. I also ran two API servers on one database with 200 buyers for the last 18 VIP tickets: exactly 18 were sold.

The same reasoning is in comments next to the code, in [ticket/store.go](backend/internal/ticket/store.go) and [booking/store.go](backend/internal/booking/store.go).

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
| Reserve and pay are separate | Unpaid tickets are off sale for up to a minute |
| Ticket list cached in memory for one second, no Redis | The list can be a second old; reserving never uses it |
| Refunds go through a transactional outbox | A worker to run |

All decisions with their reasons: [docs/Decisions.md](docs/Decisions.md). Rejected alternatives: [decision records](docs/adr/README.md).

## Availability, scale and performance

This section describes a production design. Only the parts marked **built** exist here.

### Global users

The frontend and ticket list are served from a CDN close to the buyer. Each event has one **home region** that handles all its bookings. Selling the same ticket from several regions would need cross-region agreement on every booking, which is slower and easier to get wrong. A distant buyer instead pays for one long round trip per request.

This favours consistency: if an event's home region is unreachable, its sales pause rather than risk selling a ticket twice.

### 99.99% availability

This allows about 52 minutes of downtime per year, so recovery has to be automatic.

| Failure | Answer |
| --- | --- |
| API server or zone | Servers keep no state (**built**). Run them in at least three zones behind a load balancer |
| Server dies during payment | Expiring holds, the worker and the outbox clean up (**built**) |
| Worker | Bookings continue and refunds wait (**built**). Run several; they share the work safely (**built**) |
| Postgres primary | Synchronous standby in another zone with automatic failover, so confirmed bookings survive. Clients retry with the same idempotency key |
| Whole region | Promote an asynchronous replica elsewhere. The latest bookings may be missing, so first shut off the old primary and compare with the payment provider |
| Payment provider | Payments time out after 10 seconds (**built**). Add a circuit breaker |

Also needed: rolling deploys, backward-compatible migrations, failover drills, and alerts on booking success rate, latency and waiting refunds.

### 1,000,000 daily users, 50,000 concurrent

The daily total is not the hard part. Even if 10% of users book, that is only about 1.2 bookings per second on average. The peak decides the design.

**Reads:** 50,000 open pages refreshing every 5 seconds make about 10,000 requests per second. With the cache, each API server sends Postgres about one query per second (**built**). A CDN in front would save bandwidth too.

**Bookings:** if all 50,000 users book within one minute, that is about 830 bookings or 2,500 short transactions per second. If each takes 5 ms (an assumption), about 13 database connections are busy at a time.

- A **waiting room** admits buyers at the rate the database is load-tested for. This matters most, since a popular event can sell out in seconds.
- **PgBouncer** lets many API servers share few database connections.
- **Partitioning by event** spreads the load. An order touches one event, so no transaction crosses partitions.
- **Very hot events:** all buyers look at the same first rows, and skipping many locked rows takes time. Splitting a tier into sections and starting each buyer in a random one would fix that.

### Booking p95 under 500 ms

Measured with `go run ./loadtest` on an Apple M1 laptop, with everything on the same machine and 2,000 bookings per run:

| Buyers at a time | Reserve p95 | Pay p95, including 100 ms simulated payment |
| --- | --- | --- |
| 50 (three runs) | 32 to 51 ms | 136 to 163 ms |
| 200 (one run) | 315 ms | 360 ms |

This is a sanity check, not a production load test: it has no network latency and little data. In production:

- API servers run next to the database, so only the buyer's own request crosses the world. That alone can take 200 to 300 ms, which leaves about 200 ms for the server.
- The index for free tickets leaves out sold ones, so claiming stays fast as an event sells out (**built**).
- **Payment becomes asynchronous.** A real provider can use up the 500 ms by itself. The API would return 202 at once and a worker would charge the buyer. The `paying` status and the 202 response already exist.

### When to add more infrastructure

Each tool is added when its problem appears, not before:

| Tool | Problem it solves | Here |
| --- | --- | --- |
| Docker | The app must run the same everywhere | Used from the start (**built**) |
| Redis | The database keeps answering the same question | Not needed yet. Each API server caches the ticket list for a second (**built**). Add it if that query becomes expensive or there are very many servers. It would only serve the list; Postgres still decides who gets a ticket |
| Kafka | One action has to reach many services | Not needed yet. Refunds are the only event, and the outbox delivers them (**built**). Add it when separate services, such as email or analytics, need booking events. The outbox would then feed Kafka |
| Kubernetes | One machine is not enough | Not needed yet. Docker Compose runs everything on one machine. Production needs several, but a managed container service may be enough. Add Kubernetes when there are many services to run |

**Background work alone does not need Kafka.** What matters is how many services must react to the same event:

| Need | Tool |
| --- | --- |
| One task, done later by one worker | Outbox and worker (**built**, for refunds) |
| One event, many independent services | Kafka, fed by the outbox |

With Kafka, a confirmed booking could look like this:

```mermaid
flowchart LR
  API[api] -->|booking and event, one transaction| DB[(Postgres + outbox)]
  DB --> Worker[worker]
  Worker --> Kafka
  Kafka --> Email[email: send tickets]
  Kafka --> Analytics[analytics: count sales]
  Kafka --> Fraud[fraud: check buyer]
```

Each service reads at its own pace, so if email is down, the others continue and email catches up later. A new service can subscribe without changing the booking code. The outbox stays because a crash between saving a booking and sending its event would otherwise lose the event. The worker retries, so an event can arrive twice and every service must handle duplicates.

Reserving a ticket never moves to the background: the buyer needs a yes or no at once.

More API servers do not make Postgres faster. It handles every booking, so the waiting room, PgBouncer and partitioning above matter more than any of these tools.

## Known limits

**Not safe for production:** users and payments are mocked, as the brief allows. The API trusts the `X-User-Id` header, and the client chooses whether payment succeeds. What else was left out: [docs/Decisions.md](docs/Decisions.md#known-limits).
