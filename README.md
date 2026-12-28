# Ticket Booking System

A concert ticket booking app. Buyers reserve tickets, have one minute to pay, and can never be sold a ticket that someone else has.

- **Backend:** Go and Postgres. Done.
- **Frontend:** React + TypeScript. Not built yet.

Full brief: [docs/assignment-brief.pdf](docs/assignment-brief.pdf) · More detail: [docs/](docs/README.md)

**Contents:** [Run](#run) · [API](#api) · [Preventing double-booking](#preventing-double-booking) · [Decisions and trade-offs](#decisions-and-trade-offs) · [Availability, scale and performance](#availability-scale-and-performance) · [Known limits](#known-limits)

## Run

Needs Docker. Ports 5432 and 3001 must be free.

```sh
cp backend/.env.example backend/.env
docker compose -f infra/docker-compose.yml up -d --build --wait
curl http://localhost:3001/api/tickets
```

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

Every physical ticket is one database row with one owner. Its status can only change in these ways:

```mermaid
stateDiagram-v2
  [*] --> available
  available --> held: hold
  held --> sold: confirm
  held --> available: release
  held --> available: expire
  sold --> [*]
```

The state machine rejects illegal changes, but it cannot stop a race: two buyers could both read `available` at the same moment. **Row locks decide who wins:**

```sql
SELECT * FROM tickets
WHERE tier_id = $1
  AND (status = 'available' OR (status = 'held' AND hold_expires_at < now()))
ORDER BY id LIMIT $2
FOR UPDATE SKIP LOCKED
```

`FOR UPDATE` locks the chosen rows, so no other buyer can claim them. `SKIP LOCKED` lets other buyers take the next free tickets instead of waiting. If there are too few, the whole order is rolled back.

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
| One tier of an order is sold out | Nothing is reserved |
| Buyer closes the tab while paying | The payment is still completed and recorded |
| Payment provider does not answer | Tickets are released and a refund is requested, since the buyer may have been charged |
| Server dies during payment | The hold runs out, and the worker requests a refund |

**How this was checked:** tests run against real Postgres with Go's race detector. They include 100 buyers for 10 tickets, 20 simultaneous payments for one booking, and paying at the moment a hold expires. Removing the ticket lock, the booking lock or the ownership check makes tests fail. I also ran two API servers on one database with 200 buyers for the last 18 VIP tickets: exactly 18 were sold.

## Decisions and trade-offs

The main ones, with the alternatives that were rejected, are explained in the [decision records](docs/adr/README.md).

| Decision | Why | Cost |
| --- | --- | --- |
| Postgres decides every booking | One source of truth for who owns a ticket | It carries all booking load |
| One row per ticket, not a counter per tier | Matches "the same ticket"; buyers do not compete for one counter row | More rows |
| Buyers choose quantities, the server picks tickets | Fits "1+ quantity per tier" and avoids conflicts over specific seats | No seat picking |
| `SKIP LOCKED` instead of waiting for locks | Buyers do not queue behind each other | Near the end, a buyer may see "sold out" just before another order rolls back. It can briefly undersell, never oversell |
| Reserve and pay are separate | Nobody is charged for tickets that are already gone, and the UI can show a countdown | Unpaid tickets are off sale for up to a minute |
| Expired holds are detected when read | No job has to run on time to free tickets | Every availability check needs the expiry condition, so it is defined once |
| All expiry checks use the database clock | Servers with different clocks cannot disagree | One small extra query |
| Each API server keeps the ticket list in memory for one second. No Redis | Everyone reads the same list, very often. A shared cache would save only a few queries per second and add a service to run | The list can be a second old; reserving never uses it |
| Refunds go through a transactional outbox | The refund is saved together with the failed booking, so a crash cannot lose it | A worker to run; refunds may be attempted twice, so the provider must accept a repeat |
| Outbox in Postgres, no message broker | One kind of event with one consumer | Up to a second of delay |
| GORM, with SQL migrations | Typed models that also support row locks. Migrations can be reviewed and reversed, unlike automatic ones | Models and tables are described twice |
| `looplab/fsm` for ticket states | Every allowed change is in one table | A dependency for four rules |
| Go standard library for HTTP | Its router covers all we need | Validation is written by hand |
| At most 10 tickets per tier per order | Limits bulk buying. My assumption, not in the brief | Large groups need several orders |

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

## Known limits

Mocked, as the brief allows. **Not safe for production:**

- **Users:** the API trusts the `X-User-Id` header, so anyone can act as anyone. It should come from a verified session.
- **Payments:** the client chooses whether payment succeeds. The result should come from the provider.

Left out to keep the scope small:

- **Hoarding:** one person can hold many tickets by reserving again and again without paying. Production needs a limit on open reservations per verified user, and rate limiting.
- **One concert, and every available ticket is listed at once.** A large venue needs an `events` table and a paginated list.
- **No reconciliation with the payment provider.** Refunds are retried until they succeed, but production also needs a scheduled job that compares bookings with the provider's own records.
- **No metrics or tracing**, only logs.
