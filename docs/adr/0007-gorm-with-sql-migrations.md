# ADR 0007: GORM with SQL Migrations

- Status: Accepted
- Date: 2026-12-28

## Context
The backend should use an ORM, as production systems often do. It also depends on row locks, `ON CONFLICT`, `CHECK` constraints and partial indexes.

## Decision
- GORM for queries and models. It supports `FOR UPDATE SKIP LOCKED` and `ON CONFLICT` directly.
- Tables are created by numbered SQL files, applied with goose. GORM's automatic migration is not used.
- Migrations run as their own program, `migrate`, before the API starts.

## Consequences
- Locking code uses the ORM. The SQL behind the most important query is written in a comment next to it.
- Every change to the tables can be reviewed and reversed.
- Several API servers can start at once without all trying to migrate.
- Tables are described twice, in SQL and as Go structs. The tests run the real migrations, so many mismatches show up there.

## Alternatives considered
- SQL without an ORM (pgx or sqlc): a good fit for this small project, but an ORM was preferred.
- GORM automatic migration: rejected. It does not remove old columns and offers no way back.
- Migrate when the API starts: rejected. A failed migration would stop every server.
