# Documentation

Design documents for the ticket booking system. The [project README](../README.md) covers the required topics (how to run it, double-booking, trade-offs, scale). These pages hold the detail behind it.

| Page | Contents |
| --- | --- |
| [System Design](System-Design.md) | Services, code structure, booking flow, cache, outbox |
| [ERD](ERD.md) | Tables, constraints and indexes |
| [API](API.md) | Endpoints, status codes, rules for the frontend countdown |
| [ADRs](adr/README.md) | Why each main decision was made, and what was rejected |
| [Plans](plans/README.md) | Build phases, their status and how each was checked |
| [Running the project](../infra/README.md) | Docker, local development, tests, settings |
| [Assignment brief](assignment-brief.pdf) | The original task |

## Key terms

- **Tier:** a ticket category with one price: VIP, Front Row or General Admission.
- **Ticket:** one physical ticket, stored as one row.
- **Hold:** a ticket set aside for one booking until a deadline.
- **Booking:** one buyer's order, from reservation to payment.
- **Settle:** move a booking to a final status and sell or free its tickets.
- **Outbox:** a table of refunds that still have to be carried out.
