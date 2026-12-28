# Phase 2: frontend

**Status:** not started. This page sets the scope. A detailed plan comes before any code.

## Goal

A clean, simple UI for the whole booking flow, in React + TypeScript.

## Scope

- List of tiers with price, number available and available tickets
- Choose a quantity per tier and reserve
- Countdown that starts at 1:02, following the [countdown rules](../API.md#countdown)
- Pay (simulated success or failure) and cancel
- Confirmation with ticket labels
- Clear messages for sold out, declined, expired and lost connection

## Points to settle in the detailed plan

- How a retry reuses its idempotency key after a lost connection or page reload
- How often the ticket list refreshes
- How the frontend is served in Docker
- Which automated UI tests, if any

## Check

Book, decline, cancel and expire in a real browser, and reload the page during a countdown.
