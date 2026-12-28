# ADR 0006: Idempotency Keys for Reservations

- Status: Accepted
- Date: 2026-12-28

## Context
Buyers double-click, and networks fail after the server has done its work. A repeated request must not reserve twice.

## Decision
- `POST /api/bookings` requires an `Idempotency-Key` header, chosen by the client.
- The database allows each key once per user. The booking is inserted with `ON CONFLICT DO NOTHING`, so of several identical requests only one creates a booking. The others get that booking.
- The same key with a different order is refused with 422.
- Paying needs no key. Only the request that changes the booking from `pending` to `paying` charges.

## Consequences
- Clients can always retry safely after a lost connection.
- A sold-out order saves nothing, so its key can be used again.
- A key stays tied to its booking, even after it was declined or expired. A new attempt needs a new key.
- Old keys are never deleted. A long-running system would remove them after some time.

## Alternatives considered
- Disable the button after a click: useful in the UI, but it does not help when the network fails.
- Look for an existing booking before inserting: rejected. Two requests can both find nothing.
- Keys in Redis: rejected. The key and the booking could not be saved in one transaction.
