# ADR 0003: Row Locks with SKIP LOCKED against Double-Booking

- Status: Accepted
- Date: 2026-12-28

## Context
Two buyers must never get the same ticket, even when they ask at the same moment and reach different API servers. When sales open, many buyers want tickets from the same tier at once.

## Decision
1. Each physical ticket is one row with one `booking_id`.
2. The server picks the tickets. It selects free rows with `FOR UPDATE SKIP LOCKED` and marks them as held in the same transaction.
3. If there are fewer rows than requested, the whole order is rolled back.
4. Postgres makes this decision. Locks in the API process would not work with several servers.

Locks last for a few milliseconds. During the countdown and payment, the `held` status protects the ticket instead.

## Consequences
- Buyers do not wait for each other, and claims cannot deadlock on tickets.
- Adding API servers does not weaken the protection.
- A buyer can be told "sold out" just before another order rolls back. We may briefly undersell, but never oversell.
- Buyers cannot choose a seat. *Changed by [ADR 0011](0011-choose-tickets-or-quantity.md).*
- All buyers look at the same first rows. For very large events, a tier should be split into sections.

## Alternatives considered
- `FOR UPDATE` without `SKIP LOCKED`: rejected. It is correct, but all buyers queue for the same first tickets.
- Optimistic update that checks whether the row is still free: rejected. Also correct, but buyers collide on the same tickets and have to retry.
- A counter per tier: rejected. Every buyer competes for one row, and it does not say who has which ticket.
- A lock in Redis: rejected. The lock can expire while a booking is still running, so Postgres would have to check again anyway.
- `SERIALIZABLE` transactions: rejected. Conflicts are reported as errors, so busy tiers would need many retries.
