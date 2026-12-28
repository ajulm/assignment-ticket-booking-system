-- +goose Up
CREATE TABLE tiers (
  id          text    PRIMARY KEY,
  name        text    NOT NULL,
  price_cents integer NOT NULL CHECK (price_cents > 0)
);

CREATE TABLE bookings (
  id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id         text        NOT NULL,
  idempotency_key text        NOT NULL,
  -- Requested quantity per tier, e.g. {"vip": 2, "ga": 1}. Kept so that a key
  -- reused for a different order can be detected and rejected.
  items           jsonb       NOT NULL,
  total_cents     integer     NOT NULL CHECK (total_cents > 0),
  status          text        NOT NULL DEFAULT 'pending' CHECK (status IN
                    ('pending', 'paying', 'confirmed', 'declined', 'cancelled', 'expired')),
  expires_at      timestamptz NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),

  -- A retried or double-clicked request can never create a second booking.
  UNIQUE (user_id, idempotency_key)
);

-- Finds payments that were interrupted by a crash.
CREATE INDEX bookings_paying_idx ON bookings (expires_at) WHERE status = 'paying';

-- One row per physical ticket. A ticket has a single booking_id, so it cannot
-- belong to two bookings; row locks decide who gets to set it.
CREATE TABLE tickets (
  id              integer     GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  tier_id         text        NOT NULL REFERENCES tiers (id),
  label           text        NOT NULL UNIQUE,
  status          text        NOT NULL DEFAULT 'available',
  booking_id      uuid        REFERENCES bookings (id),
  hold_expires_at timestamptz,

  CHECK (
    (status = 'available' AND booking_id IS NULL     AND hold_expires_at IS NULL) OR
    (status = 'held'      AND booking_id IS NOT NULL AND hold_expires_at IS NOT NULL) OR
    (status = 'sold'      AND booking_id IS NOT NULL AND hold_expires_at IS NULL)
  )
);

-- Finds claimable tickets in a tier. Sold tickets are left out of the index, so
-- claiming stays fast as the concert sells out.
CREATE INDEX tickets_unsold_idx ON tickets (tier_id, id) WHERE status <> 'sold';

CREATE INDEX tickets_booking_idx ON tickets (booking_id);

-- +goose Down
DROP TABLE tickets;
DROP TABLE bookings;
DROP TABLE tiers;
