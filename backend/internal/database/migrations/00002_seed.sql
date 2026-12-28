-- +goose Up
INSERT INTO tiers (id, name, price_cents) VALUES
  ('vip',       'VIP',               10000),
  ('front_row', 'Front Row',          5000),
  ('ga',        'General Admission',  1000);

INSERT INTO tickets (tier_id, label)
SELECT 'vip', 'VIP-' || lpad(n::text, 3, '0') FROM generate_series(1, 20) AS n;

INSERT INTO tickets (tier_id, label)
SELECT 'front_row', 'FR-' || lpad(n::text, 3, '0') FROM generate_series(1, 50) AS n;

INSERT INTO tickets (tier_id, label)
SELECT 'ga', 'GA-' || lpad(n::text, 3, '0') FROM generate_series(1, 200) AS n;

-- +goose Down
DELETE FROM tickets;
DELETE FROM tiers;
