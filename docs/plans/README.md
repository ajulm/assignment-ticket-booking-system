# Plans

Build order for the project. The reasons behind the decisions are in the [ADRs](../adr/README.md).

| Phase | Scope | Depends on | Status |
| --- | --- | --- | --- |
| [1](phase-1-core-backend.md) | Core backend: tickets, bookings, locking, tests | | Planned |
| [2](phase-2-frontend.md) | React + TypeScript frontend | 1 | Planned, needs a detailed plan |
| [3](phase-3-backend-extras.md) | Ticket list cache, outbox and worker, Docker, load test | 1 | Planned |

The order was chosen so that a complete submission exists after phase 2.

## Rules for every phase

- Each step ends with a check that shows it works.
- Code that prevents double-booking has a test that fails when the protection is removed.
- A change to tables, endpoints or the booking flow updates [ERD](../ERD.md), [API](../API.md) or [System Design](../System-Design.md).
- A new main decision gets an ADR.

## Requirements from the brief

| Requirement | Where | Status |
| --- | --- | --- |
| Tiers and prices | Phase 1 | Planned |
| No double-booking under race conditions | Phase 1, [ADR 0003](../adr/0003-row-locks-with-skip-locked.md) | Planned |
| Booking API, 1 or more per tier | Phase 1 | Planned |
| Simulated payment | Phase 1 | Planned |
| Comments in the code on concurrency | Phase 1, `ticket/store.go` | Planned |
| UI to view tickets and book | Phase 2 | Planned |
| Trade-offs, 99.99%, scale and p95 discussed | [Project README](../../README.md) | Planned |
| Tests (optional) | Phases 1 and 3 | Planned |
