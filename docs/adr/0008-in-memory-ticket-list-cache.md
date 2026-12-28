# ADR 0008: Ticket List Cached in Memory, without Redis

- Status: Accepted
- Date: 2026-12-28

## Context
With 50,000 open pages refreshing every 5 seconds, the ticket list is read about 10,000 times per second. Everyone gets the same answer, which is about 7 KB.

## Decision
- Each API server keeps the response of `GET /api/tickets` in its own memory for **one second**.
- When it is too old, one request per server runs the query and the others wait for its result.
- The list expires by time only. Bookings do not clear it.
- Nothing else is cached. Holds, payments and sales are always decided by Postgres.
- No Redis.

## Consequences
- Postgres gets about one list query per second per API server, however many buyers there are. With 20 servers, that is about 20 per second.
- Reads need no network call and no extra service that can fail.
- The list can be a second old. A ticket shown there may already be gone, and the reservation then fails with "sold out".
- Two servers can show slightly different lists for up to a second.
- One second is less than the two extra seconds of the UI countdown ([ADR 0005](0005-reserve-then-pay-with-countdown.md)), so expired tickets are listed again when the countdown ends. **This limit must stay below two seconds.**

## Alternatives considered
- Redis, shared by all servers: built first, then removed. It would save a few small queries per second, but every read becomes a network call, and Redis would send about 70 MB per second at the target load. It also needs timeouts and a fallback. Redis becomes useful when servers must share something, such as rate limits or a waiting room.
- Clear the cache on every booking: rejected. During a rush it would be cleared all the time.
- No cache: enough for this demo, but not for the target load.
