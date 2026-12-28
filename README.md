# Ticket Booking System

An end-to-end concert ticket booking app with a React + TypeScript frontend and a TypeScript (Node.js) backend. Its central requirement is that two users can never book the same ticket, even under concurrent requests.

Full brief: [docs/assignment-brief.pdf](docs/assignment-brief.pdf)

## Scope

| Tier | Price (USD) |
| --- | --- |
| VIP | $100 |
| Front Row | $50 |
| General Admission (GA) | $10 |

- View available tickets
- Book one or more tickets per tier, through the UI and the API
- Prevent double-booking under race conditions
- Accept bookings from any country, with prices shown in USD
- Simulate payment success and failure

Authentication, user management and real payment providers are out of scope.

## Running locally

_To be added._

## Preventing double-booking

_To be added._

## Design decisions and trade-offs

_To be added._

## Scaling and reliability

These targets are discussed as design intent, not implemented.

| Target | Goal | Approach |
| --- | --- | --- |
| Availability | 99.99% | _To be added_ |
| Scale | ~1,000,000 daily active users, ~50,000 peak concurrent | _To be added_ |
| Booking latency | p95 < 500 ms | _To be added_ |
