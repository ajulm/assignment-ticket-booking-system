# Phase 2: frontend

**Status:** done.

**Changed later:** buyers click specific tickets instead of choosing a quantity. See [ADR 0011](../adr/0011-choose-tickets-or-quantity.md).

## Goal

A clean, simple UI for the whole booking flow, in React + TypeScript. The backend does not change.

## Scope

- List of tiers with price, number available and available tickets
- Choose a quantity per tier and reserve
- Countdown that starts at 1:02, following the [countdown rules](../API.md#countdown)
- Pay (simulated success or failure) and cancel
- Confirmation with ticket labels
- Clear messages for sold out, declined, expired and lost connection

Left out, since the brief does not ask for them: seat picking, booking history, login, dark mode, translations.

## Stack

| Choice | Why |
| --- | --- |
| Vite, React, strict TypeScript | A static build is enough; nothing needs server rendering |
| `fetch` and small hooks, no data or state library | Only five endpoints |
| One CSS file | Only one screen |
| No router | The booking status decides what is shown |
| nginx in Docker, on `localhost:3000` | Serves the build and forwards `/api` to the API |

The API sends no CORS headers, so the UI and the API must share one origin. nginx does this in Docker and the Vite proxy does it in development.

## Screen

```
Concert Tickets                         You are: buyer-7f3a
┌ VIP $100 ────┐ ┌ Front Row $50 ┐ ┌ GA $10 ───────┐
│ 18 available │ │ 50 available  │ │ 200 available │
│ VIP-003 ...  │ │ FR-001 ...    │ │ GA-001 ...    │  scrolls
│  [-] 2 [+]   │ │  [-] 0 [+]    │ │  [-] 1 [+]    │
└──────────────┘ └───────────────┘ └───────────────┘
Total $210.00                               [Reserve]
```

After reserving, a panel shows the booking:

| Status | Panel |
| --- | --- |
| `pending` | Ticket labels, total, countdown, **Pay**, **Simulate declined payment**, **Cancel** |
| `paying` | "Payment in progress", no countdown |
| `confirmed` | Ticket labels, **Book more** |
| `declined`, `expired`, `cancelled` | Reason, quantity per tier, **Choose again** |

Failed bookings show quantities from `items`, because the API returns no ticket labels for them.

## Behaviour

### Users

Each tab gets a random user ID in `sessionStorage`, so two new tabs are two buyers. A *duplicated* tab copies the storage and stays the same buyer. This is safe, but instructions for trying out a race must say "open a new tab".

### API responses

Pay and cancel return a normal `{"booking": ...}` body with 402 and 409, while `sold_out` is a 409 with `{"error": ...}`. `api.ts` therefore looks at the body, not only at the status code.

Requests time out after 10 seconds, and Pay after 20, because the server may take 15 seconds to settle a payment.

### Reserving

The idempotency key, the items and the time are saved in `sessionStorage` **before** the request is sent. Every new order gets a new key.

| Result | What the UI does |
| --- | --- |
| 200 or 201 | Save the booking ID and show the booking |
| 409 `sold_out` | Clear the saved order, show the message, refresh the list |
| Any other 4xx | Clear the saved order, show the message |
| Network error, timeout or 5xx | Result unknown: the booking may exist. Keep the order and lock the quantities. Offer **Try again** (same key and items) and **Start over** |
| Page reloaded before the result | Send the order again if it is less than 60 seconds old, otherwise drop it. An old tab must not reserve by surprise |

**Start over** clears the order and says that tickets may stay reserved for up to a minute.

### Paying and cancelling

- If the response is lost, read the booking again and show its status. While it is `pending`, Pay and Cancel can be used again.
- While a booking is `paying`, read it every second. The API settles it at the latest when its 30-second payment hold ends.
- If the booking no longer exists (404), clear the saved state and show the ticket list.
- For `declined` and `expired`, add "If you were charged, you will be refunded." The API does not say whether a charge was made.

### Countdown

- Calculated from a deadline instead of counted down in steps, so it stays right when the browser slows down a background tab.
- The booking is read again after a reload and when the tab gets focus.
- At zero, Pay is disabled, and the booking and the ticket list are loaded again.

### Ticket list

- Refreshed every 5 seconds, as assumed in [the scaling section](../../README.md#availability-scale-and-performance). Paused while the tab is hidden.
- If fewer tickets remain than the buyer chose, show a warning and disable Reserve. Never change the quantity silently.

### Accessibility

Native buttons and labels. Screen readers announce status changes, but not every second of the countdown.

## Files

```
frontend/
├── src/
│   ├── main.tsx, App.tsx, styles.css
│   ├── api.ts              types, requests, errors, timeouts
│   ├── useTickets.ts       ticket list refresh
│   ├── useBooking.ts       reserve, pay, cancel, recovery
│   ├── TierCard.tsx
│   └── BookingPanel.tsx    includes the countdown
├── e2e/                    Playwright tests, their config and database setup
└── index.html, package.json, tsconfig.json, vite.config.ts
infra/
├── frontend.Dockerfile
└── nginx.conf
```

Docker and nginx files are in `infra/`. The npm, TypeScript and Vite files stay in `frontend/`, where those tools look for them.

## Steps

| # | Step | Check |
| --- | --- | --- |
| 1 | Project setup, proxy, `api.ts` | Type check and build pass, live tickets load |
| 2 | Tier cards, quantities, list refresh | A booking made with `curl` shows up within about 6 seconds |
| 3 | Reserve, pay, cancel, countdown | Every status can be reached in a browser |
| 4 | Recovery after a reload or lost connection | A dropped response and a retry give one booking |
| 5 | Playwright tests | All pass, twice in a row |
| 6 | Docker, READMEs, recovery section in [System Design](../System-Design.md) | A clean clone starts with the documented commands |

No new ADR: [ADR 0006](../adr/0006-idempotency-keys.md) already covers safe retries.

## Tests

Playwright runs against the real API and Postgres, because the risk lies in how browser and API work together. There are no component tests.

The tests sell tickets, so they must not use the development data. Each run creates the database `tickets_e2e` again and starts its own API (port 3002) and Vite server (port 5174). The slow expiry test runs beside the others and uses its own tier. They need Docker, Go and Node.

1. Book and pay
2. Declined payment
3. Cancel
4. Reservation expires (waits about 62 seconds)
5. Reload during the countdown
6. Reserve response lost, then **Try again**: one booking
7. API unreachable while reserving, then **Start over**
8. Pay response lost: the UI shows the booking as confirmed
9. Two buyers want the last ticket: one gets it, the other sees "sold out"
