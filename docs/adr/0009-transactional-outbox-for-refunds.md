# ADR 0009: Transactional Outbox for Refunds

- Status: Accepted
- Date: 2026-12-28

## Context
Sometimes a buyer has paid, or may have paid, but gets no tickets. If the server called the refund right after saving the booking and died in between, the refund would be lost.

## Decision
1. A refund is saved as a row in the `outbox` table, in the same transaction that settles the booking.
2. A worker checks the table every second and calls the refund.
3. Failed refunds are retried, waiting longer each time, up to 5 minutes.
4. The worker also settles bookings that are stuck in `paying` after a crash. Without this, no row would be written for them until someone reads the booking.

## Consequences
- Once a booking is settled, its refund cannot be lost.
- Several workers can run at once. `SKIP LOCKED` gives each a different row.
- A refund can be **sent twice** if a worker dies right after sending it. The payment provider must recognise the booking ID and refund once.
- If the worker is down, refunds wait. Bookings and expired tickets are not affected.
- Another program to run and monitor. Production needs an alert on refunds that wait too long.

## Alternatives considered
- Call the refund directly after the transaction: rejected. A crash in between loses it.
- Call it inside the transaction: rejected. A slow provider would keep rows locked, and a rollback cannot undo a refund.
- A queue in Redis, Kafka or RabbitMQ: rejected. There is one kind of event and one consumer, and saving the event together with the booking would still need an outbox.
