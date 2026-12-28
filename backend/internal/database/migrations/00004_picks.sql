-- +goose Up

-- IDs of the tickets the buyer chose per tier, e.g. {"vip": [3]}. Like items, kept so
-- that a key reused for a different order can be detected and rejected.
ALTER TABLE bookings ADD COLUMN picks jsonb NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE bookings DROP COLUMN picks;
