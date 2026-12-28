-- +goose Up

-- Side effects that must not get lost. A row is inserted in the same transaction
-- as the change that causes it, and a worker carries it out afterwards.
CREATE TABLE outbox (
  id              bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  type            text        NOT NULL CHECK (type IN ('refund_requested')),
  booking_id      uuid        NOT NULL REFERENCES bookings (id),
  payload         jsonb       NOT NULL,
  attempts        integer     NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  processed_at    timestamptz,
  last_error      text,
  created_at      timestamptz NOT NULL DEFAULT now(),

  -- At most one refund per booking.
  UNIQUE (type, booking_id)
);

CREATE INDEX outbox_due_idx ON outbox (next_attempt_at) WHERE processed_at IS NULL;

-- +goose Down
DROP TABLE outbox;
