# ADR 0005: Reserve, then Pay, with a Countdown

- Status: Accepted
- Date: 2026-12-28

## Context
Buyers need time to pay, and nobody should be charged for tickets that are already gone. Tickets of buyers who leave must return to sale.

## Decision
1. Reserving and paying are separate requests. Reserving holds the tickets for **60 seconds**.
2. The API returns the seconds that remain, not a time of day. The UI counts down by itself.
3. The UI shows **two seconds more** than the server allows, so it starts at 1:02.
4. When payment starts, the hold is extended by 30 seconds, so it cannot end during the charge.
5. No job frees expired tickets. Queries treat a hold with a past deadline as free.

## Consequences
- When the UI reaches zero, the hold has certainly ended. The refreshed list already shows the tickets as available.
- A payment in the last two seconds shown can be refused. Nothing is charged, but the UI has to explain it.
- Unpaid tickets are off sale for up to a minute.
- One person can keep holding tickets without paying. Production needs a limit per verified user.
- Every query for free tickets needs the deadline condition, so it is defined once in `ticket/store.go`.

## Alternatives considered
- One request that reserves and pays: rejected. The buyer would not see that the tickets are theirs, or how long.
- UI shows less time than the server allows: this avoids refused payments at the end, but the UI would reach zero while the tickets are still held, so a refreshed list would be wrong for a moment.
- Keep a transaction open during the countdown: rejected. It would use one database connection per waiting buyer.
- A job that frees expired tickets: rejected. Tickets would stay blocked whenever it is late or down.
- Holds stored in Redis with an expiry: rejected. Holds could be lost when Redis restarts, and the same ticket could be sold twice.
