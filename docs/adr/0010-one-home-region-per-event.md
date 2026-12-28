# ADR 0010: One Home Region per Event

- Status: Accepted as design, not built
- Date: 2026-12-28

## Context
Buyers can be anywhere in the world. The brief asks how the system would reach 99.99% availability, but not to build it for several regions.

## Decision
- The frontend and the ticket list are served from a CDN close to the buyer.
- Each event has one home region. All its reservations and payments are handled there.
- Different events can have different home regions.

## Consequences
- The locks of one Postgres database are enough to prevent double-booking.
- A distant buyer waits for one long round trip per request, about 200 to 300 ms.
- If the home region cannot be reached, sales for its events stop until another region takes over. Selling a ticket twice would be worse.
- Before another region takes over, the old database must be shut off. The latest bookings must be compared with the payment provider.

## Alternatives considered
- Accept bookings in every region and resolve conflicts later: rejected. Two buyers could both be told they have the same ticket.
- A database that spans regions, such as Spanner or CockroachDB: rejected. It is correct, but every booking would wait for other regions, and it is more to operate.
- A fixed share of tickets per region: rejected for now. It is fast, but one region can sell out while another still has tickets.
