#!/bin/sh
# Creates the database tickets_e2e again and starts an API on it.
set -eu
cd "$(dirname "$0")/../../backend"

docker compose -f ../infra/docker-compose.yml up -d --wait db
docker compose -f ../infra/docker-compose.yml exec -T db sh -c '
  psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
    -c "DROP DATABASE IF EXISTS tickets_e2e WITH (FORCE)" \
    -c "CREATE DATABASE tickets_e2e"'

. ./.env
export DATABASE_URL="${DATABASE_URL%/*}/tickets_e2e?sslmode=disable"
export PORT=3002
go run ./cmd/migrate
exec go run ./cmd/api
