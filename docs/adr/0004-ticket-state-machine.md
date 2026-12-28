# ADR 0004: State Machine for Tickets

- Status: Accepted
- Date: 2026-12-28

## Context
A ticket is reserved, sold, released or expires. These changes happen in several places, and a mistake such as releasing a sold ticket must not go unnoticed.

## Decision
- Tickets have the statuses `available`, `held` and `sold`. The four allowed changes are listed in one table in `ticket/fsm.go`, using the `looplab/fsm` library.
- Every status change goes through that table. Anything else returns an error, which rolls back the transaction.
- The library keeps its state in memory, so a machine is created from the status of the locked row each time.
- Booking status stays a plain column. It is changed in few places, always under a lock on the booking row.

## Consequences
- All rules are visible in one place, and one test covers all 12 combinations of status and event.
- A sold ticket can never go back on sale. Refunding a completed sale would need a new transition.
- The state machine does **not** prevent races. Two buyers could both read `available`. Row locks prevent that ([ADR 0003](0003-row-locks-with-skip-locked.md)).
- One more dependency.

## Alternatives considered
- `qmuntal/stateless`: rejected. It is a good library, but its guards and nested states are not needed here.
- A small map of our own: possible with about 20 lines. The library was preferred because its table is easy to read and it is widely used.
- Database triggers: rejected. They hide the rules from people who read the Go code.
