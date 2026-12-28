# API

Base URL for local use: `http://localhost:3001`. Requests and responses are JSON.

| Method and path | Purpose | Headers |
| --- | --- | --- |
| `GET /api/health` | Check that the API is up | |
| `GET /api/tickets` | List tiers and available tickets | |
| `POST /api/bookings` | Reserve tickets for 60 seconds | `X-User-Id`, `Idempotency-Key` |
| `GET /api/bookings/{id}` | Read a booking | `X-User-Id` |
| `POST /api/bookings/{id}/pay` | Pay for a booking | `X-User-Id` |
| `POST /api/bookings/{id}/cancel` | Give the tickets back | `X-User-Id` |

`X-User-Id` can be any text up to 200 bytes. Users are mocked, so the API trusts it. Users only see their own bookings; any other ID gives 404.

## `GET /api/tickets`

```json
{
  "tiers": [
    {
      "id": "vip",
      "name": "VIP",
      "priceCents": 10000,
      "available": 20,
      "tickets": [{ "id": 1, "label": "VIP-001" }]
    }
  ]
}
```

The list can be about one second old. Reserving always checks the current state.

## `POST /api/bookings`

```json
{ "items": [{ "tier": "vip", "quantity": 2 }, { "tier": "ga", "quantity": 1 }] }
```

Each tier may appear once, with a quantity from 1 to 10. The order is all or nothing.

To choose specific tickets, add their IDs from `GET /api/tickets`. The server picks the rest of the quantity. This asks for ticket 3 and any second VIP ticket:

```json
{ "items": [{ "tier": "vip", "quantity": 2, "ticketIds": [3] }] }
```

```json
{
  "booking": {
    "id": "720f198b-313a-435f-b0d7-2b70d13eefb4",
    "status": "pending",
    "items": { "ga": 1, "vip": 2 },
    "totalCents": 21000,
    "tickets": ["VIP-001", "VIP-002", "GA-001"],
    "expiresInSeconds": 60
  }
}
```

| Status | Meaning |
| --- | --- |
| 201 | Tickets reserved |
| 200 | This key was already used for the same order. Returns that booking in its current status |
| 400 | Invalid request |
| 409 `sold_out` | Not enough tickets. Nothing was saved, so the key can be used again |
| 409 `ticket_taken` | A chosen ticket is no longer free. `message` names it. Nothing was saved, so the key can be used again |
| 422 `idempotency_key_reused` | This key was already used for a different order, including different `ticketIds` |

**Idempotency-Key:** create one per order and send the same one when retrying after a network error. After a declined, cancelled or expired booking, use a new key.

## `POST /api/bookings/{id}/pay`

```json
{ "simulatePayment": "success" }
```

Use `"failure"` to simulate a declined payment.

| Status | Booking status | Meaning |
| --- | --- | --- |
| 200 | `confirmed` | Paid. Also returned when repeated |
| 202 | `paying` | Another request is already paying. Read the booking again shortly |
| 402 | `declined` | Payment failed, tickets released |
| 409 | `expired` or `cancelled` | The tickets are no longer reserved |

The response always contains the booking. If tickets were lost although the payment succeeded, the buyer is refunded.

## `POST /api/bookings/{id}/cancel`

No body. Returns 200 with the `cancelled` booking, also when repeated. Returns 409 with the booking if it is no longer `pending`.

## `GET /api/bookings/{id}`

Returns 200 with the booking. `expiresInSeconds` is included only while it is `pending`.

## Errors

```json
{ "error": "sold_out", "message": "Not enough tickets left in tier vip" }
```

| Status | `error` |
| --- | --- |
| 400 | `invalid_request` |
| 404 | `not_found` |
| 409 | `sold_out`, `ticket_taken` |
| 413 | `too_large` |
| 422 | `idempotency_key_reused` |
| 500 | `internal_error` |

## Countdown

Rules for the frontend ([ADR 0005](adr/0005-reserve-then-pay-with-countdown.md)):

1. Start from `expiresInSeconds` **plus 2**, so a new reservation shows 1:02.
2. Count down in the browser. Do not poll the API for the time.
3. After a page reload, read the booking again and use its new `expiresInSeconds`.
4. At zero, disable Pay, reload the ticket list and let the buyer choose again.
5. If Pay returns 409 in the last two seconds, show the same "reservation expired" message. Nothing was charged.
