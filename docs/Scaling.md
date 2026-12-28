# Availability, scale and performance

This section describes a production design. Only the parts marked **built** exist here.

## Global users

The frontend and ticket list are served from a CDN close to the buyer. Each event has one **home region** that handles all its bookings. Selling the same ticket from several regions would need cross-region agreement on every booking, which is slower and easier to get wrong. A distant buyer instead pays for one long round trip per request.

This favours consistency: if an event's home region is unreachable, its sales pause rather than risk selling a ticket twice.

## 99.99% availability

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

## 1,000,000 daily users, 50,000 concurrent

The daily total is not the hard part. Even if 10% of users book, that is only about 1.2 bookings per second on average. The peak decides the design.

**Reads:** 50,000 open pages refreshing every 5 seconds make about 10,000 requests per second. With the cache, each API server sends Postgres about one query per second (**built**). A CDN in front would save bandwidth too.

**Bookings:** if all 50,000 users book within one minute, that is about 830 bookings or 2,500 short transactions per second. If each takes 5 ms (an assumption), about 13 database connections are busy at a time.

- A **waiting room** admits buyers at the rate the database is load-tested for. This matters most, since a popular event can sell out in seconds.
- **PgBouncer** lets many API servers share few database connections.
- **Partitioning by event** spreads the load. An order touches one event, so no transaction crosses partitions.
- **Very hot events:** all buyers look at the same first rows, and skipping many locked rows takes time. Splitting a tier into sections and starting each buyer in a random one would fix that.

## Booking p95 under 500 ms

Measured with `go run ./loadtest` on an Apple M1 laptop, with everything on the same machine and 2,000 bookings per run:

| Buyers at a time | Reserve p95 | Pay p95, including 100 ms simulated payment |
| --- | --- | --- |
| 50 (three runs) | 32 to 51 ms | 136 to 163 ms |
| 200 (one run) | 315 ms | 360 ms |

This is a sanity check, not a production load test: it has no network latency and little data. In production:

- API servers run next to the database, so only the buyer's own request crosses the world. That alone can take 200 to 300 ms, which leaves about 200 ms for the server.
- The index for free tickets leaves out sold ones, so claiming stays fast as an event sells out (**built**).
- **Payment becomes asynchronous.** A real provider can use up the 500 ms by itself. The API would return 202 at once and a worker would charge the buyer. The `paying` status and the 202 response already exist.
