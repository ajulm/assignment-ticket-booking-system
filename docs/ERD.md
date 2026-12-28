# Data Model

Created by the SQL files in [backend/internal/database/migrations/](../backend/internal/database/migrations/).

```mermaid
erDiagram
  TIERS ||--o{ TICKETS : "has"
  BOOKINGS |o--o{ TICKETS : "holds or owns"
  BOOKINGS ||--o| OUTBOX : "refund"

  TIERS {
    text id PK "vip, front_row, ga"
    text name
    integer price_cents
  }
  BOOKINGS {
    uuid id PK
    text user_id "unique with idempotency_key"
    text idempotency_key
    jsonb items "quantity per tier"
    jsonb picks "chosen ticket IDs per tier"
    integer total_cents
    text status
    timestamptz expires_at
    timestamptz created_at
  }
  TICKETS {
    integer id PK
    text tier_id FK
    text label UK "e.g. VIP-001"
    text status "available, held, sold"
    uuid booking_id FK "nullable"
    timestamptz hold_expires_at "nullable"
  }
  OUTBOX {
    bigint id PK
    text type "refund_requested"
    uuid booking_id FK "unique with type"
    jsonb payload "amount"
    integer attempts
    timestamptz next_attempt_at
    timestamptz processed_at "nullable"
    text last_error "nullable"
    timestamptz created_at
  }
```

## Rules enforced by the database

| Rule | How |
| --- | --- |
| A ticket belongs to at most one booking | One `booking_id` column per ticket |
| Ticket columns match the status | `CHECK`, see below |
| One booking per user and idempotency key | `UNIQUE (user_id, idempotency_key)` |
| At most one refund per booking | `UNIQUE (type, booking_id)` on `outbox` |
| Only known statuses and event types | `CHECK` |
| Prices and totals are positive | `CHECK` |

| Ticket status | `booking_id` | `hold_expires_at` |
| --- | --- | --- |
| `available` | null | null |
| `held` | set | set |
| `sold` | set | null |

## Indexes

| Index | Purpose |
| --- | --- |
| `tickets_unsold_idx (tier_id, id)`, without sold tickets | Find free tickets. Stays small as the event sells out |
| `tickets_booking_idx (booking_id)` | Find the tickets of a booking |
| `bookings_paying_idx (expires_at)`, only `paying` | Find interrupted payments |
| `outbox_due_idx (next_attempt_at)`, only unprocessed | Find refunds that are due |

## Notes

- Money is stored as whole cents, so there are no rounding errors.
- A free ticket is `available`, or `held` with a `hold_expires_at` in the past. See [Expired holds](System-Design.md#5-expired-holds).
- Seed data: 20 VIP at $100, 50 Front Row at $50, 200 General Admission at $10.
- There is no `events` table, because the app sells one concert.
