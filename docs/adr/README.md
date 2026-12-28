# Architectural Decision Records

One page per main decision: the problem, the choice, its costs and what was rejected. Start a new one from the [template](0001-template.md) and use the next number. If a decision changes, write a new record and mark the old one as replaced.

| ADR | Decision |
| --- | --- |
| [0002](0002-go-with-standard-library-http.md) | Go with the standard library for HTTP |
| [0003](0003-row-locks-with-skip-locked.md) | Row locks with `SKIP LOCKED` against double-booking |
| [0004](0004-ticket-state-machine.md) | State machine for tickets |
| [0005](0005-reserve-then-pay-with-countdown.md) | Reserve, then pay, with a countdown |
| [0006](0006-idempotency-keys.md) | Idempotency keys for reservations |
| [0007](0007-gorm-with-sql-migrations.md) | GORM with SQL migrations |
| [0008](0008-in-memory-ticket-list-cache.md) | Ticket list cached in memory, without Redis |
| [0009](0009-transactional-outbox-for-refunds.md) | Transactional outbox for refunds |
| [0010](0010-one-home-region-per-event.md) | One home region per event (design only) |
| [0011](0011-choose-tickets-or-quantity.md) | Choose tickets, or just a quantity |
