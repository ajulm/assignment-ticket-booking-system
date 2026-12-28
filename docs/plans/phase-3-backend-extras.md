# Phase 3: backend extras

**Status:** done.

The brief does not require these. They make the scale and reliability design concrete.

## Steps

1. **One-second cache** for the ticket list ([ADR 0008](../adr/0008-in-memory-ticket-list-cache.md)).
2. **Outbox and worker** for refunds ([ADR 0009](../adr/0009-transactional-outbox-for-refunds.md)).
3. **Everything in Docker:** one image for `api`, `worker` and `migrate`.
4. **Load test** that reports p50 and p95.

## Checks

| What | Result |
| --- | --- |
| 200 simultaneous reads on an empty cache | One query, or two on a slow machine |
| Hold ends while the list is cached | Tickets listed again within 2 seconds |
| Failed refund | Recorded, retried, then refunded once |
| Four workers, 30 refunds | Each delivered once |
| Booking stuck in `paying` | Worker settles it and requests a refund |
| API stopped during a payment | The payment is completed first |
| Two API servers, 200 buyers, last 18 VIP tickets | Exactly 18 sold |
| p95 with 50 buyers at a time, on a laptop | Reserve 32 to 51 ms, pay 136 to 163 ms |

**Changed on the way:** the cache was first built with Redis. It was replaced by memory in each API server, because sharing one small list between servers saved almost nothing and added a service that can fail.
