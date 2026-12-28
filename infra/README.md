# Running the project

Everything here is for local use. [docker-compose.yml](docker-compose.yml) defines these services:

| Service | Address | Purpose |
| --- | --- | --- |
| `db` | `localhost:5432` | Postgres 17 |
| `migrate` | | Applies database migrations, then exits |
| `frontend` | `localhost:3000` | nginx: serves the UI, forwards `/api` to `api` |
| `api` | `localhost:3001` | HTTP API |
| `worker` | | Delivers refunds, settles interrupted payments |

Run all commands from the repository root. First, create your local settings:

```sh
cp backend/.env.example backend/.env
```

## Everything in Docker

Needs only Docker.

```sh
docker compose -f infra/docker-compose.yml up -d --build --wait
```

Then open <http://localhost:3000>.

The first build takes a few minutes.

## Local development

Needs Docker, Go 1.27 or newer and Node 26. Only Postgres runs in Docker:

```sh
docker compose -f infra/docker-compose.yml up -d --wait db
cd backend
go run ./cmd/migrate
go run ./cmd/api       # terminal 1
go run ./cmd/worker    # terminal 2
```

The frontend, with live reload on <http://localhost:5173>:

```sh
cd frontend
npm install
npm run dev            # terminal 3
```

If the `api` container is running, stop it first, since both use port 3001:

```sh
docker compose -f infra/docker-compose.yml stop api worker
```

## Tests

With `db` running:

```sh
cd backend
go test -race ./...
go run ./loadtest
```

Both use a separate database, `tickets_test`, which is dropped and created again on each run. Do not run them at the same time.

Browser tests, which take about a minute:

```sh
cd frontend
npm install
npx playwright install chromium   # once
npm run test:e2e
```

They create the database `tickets_e2e` again on each run and start their own API (port 3002) and Vite server (port 5174), so your own bookings are not touched.

## Logs

```sh
docker compose -f infra/docker-compose.yml logs -f api worker
```

| Line | Meaning |
| --- | --- |
| `request method=POST path=... status=201 ms=12` | One per request. 5xx is logged as `ERROR`. Successful `/api/health` and `/api/tickets` requests are left out, because they are constant |
| `booking reserved`, `paying`, `confirmed`, `declined`, `cancelled`, `expired` | One per status change, written after it was saved. Search for a booking ID to see its history |
| `sold out tier=vip`, `tickets taken tier=vip` | An order was refused |
| `refunding any charge` | The worker carried out a refund |

User IDs, idempotency keys and request bodies are never logged.

## Settings

Set in `backend/.env`. Variables that are already set in the environment win over the file.

| Variable | Used by | Default |
| --- | --- | --- |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | Postgres container, when its volume is first created | |
| `DATABASE_URL` | `api`, `worker`, `migrate`, tests | none, required |
| `PORT` | `api` | `3001` |
| `DB_MAX_OPEN_CONNS` | `api` | `20` |
| `TEST_DATABASE_URL` | Tests, load test | |

In Docker, `DATABASE_URL` comes from `docker-compose.yml`, because services reach each other by name there. If you change the Postgres password, change it in both places.

## Stop and reset

```sh
# Stop, keeping the data
docker compose -f infra/docker-compose.yml down

# Stop and delete all bookings and tickets
docker compose -f infra/docker-compose.yml down -v
```

## Troubleshooting

| Problem | Cause |
| --- | --- |
| `port is already allocated` | Another program uses 3000, 3001 or 5432. Stop it and try again |
| `DATABASE_URL is not set` | `backend/.env` is missing, or the command was not run from `backend/` |
| `relation "tiers" does not exist` | The migrations have not run: `go run ./cmd/migrate` |
