# Phase 1: core backend

**Status:** planned.

## Goal

An API that reserves, sells and releases tickets, and never sells one twice.

## Steps

1. **Scaffold.** Go module, settings from the environment, Postgres in Docker, health endpoint.
2. **Tables and seed data.** Migrations for tiers, bookings and tickets, with constraints that reject inconsistent tickets.
3. **Ticket list.** Tiers with prices, counts and available tickets.
4. **Ticket state machine.** `available`, `held`, `sold`, and the four allowed changes.
5. **Bookings.** Reserve with a 60 second hold, pay, cancel, and idempotency keys.
6. **Tests** against a separate Postgres database.
7. **README.**

## Checks

| What | Expected |
| --- | --- |
| 100 buyers for 10 tickets | Exactly 10 confirmed, 10 different tickets |
| 40 large orders over two tiers | No deadlock, no ticket sold twice |
| 20 simultaneous requests with one key | One booking |
| 20 simultaneous payments | One charge |
| Cancel and pay at the same time | Exactly one wins |
| Pay at the moment the hold ends | Never charged without all tickets |
| Late payment, tickets already taken | Refund, new buyer keeps the tickets |
| Late payment, tickets still free | Confirmed |
| Buyer disconnects while paying | Booking is still confirmed |
| Payment provider does not answer | Tickets released, refund requested |

All must pass with Go's race detector. To prove the tests are useful, remove each of these in a copy of the code and confirm that tests fail: the ticket lock, the booking lock, and the check that a booking still owns all its tickets.
