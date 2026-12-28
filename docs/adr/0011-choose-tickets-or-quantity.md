# ADR 0011: Choose Tickets, or Just a Quantity

- Status: Accepted
- Date: 2026-12-28

## Context
At first, buyers could only choose a quantity. They should also be able to click the tickets they want, without making sales slower or less safe.

## Decision
1. An order has a quantity per tier and, optionally, the IDs of chosen tickets. The server picks the rest.
2. Chosen tickets are claimed with the same row locks and `SKIP LOCKED` as before.
3. If a chosen ticket is not free, the whole order is refused and the message names the ticket. The server never swaps it for another one.
4. The chosen IDs are saved with the booking, so an idempotency key covers them too.
5. The UI only offers clicking tickets. Orders with just a quantity are available through the API.
6. Clicking only selects. Tickets are held when the buyer presses Reserve.

## Consequences
- Claims still never wait for each other, so they cannot deadlock.
- Popular tickets lead to more refused orders. For a very busy sale, the UI should also offer "any ticket", which the API already supports.
- A ticket can be refused although the other buyer's order fails a moment later. The buyer can try again.

## Alternatives considered
- Hold a ticket as soon as it is clicked: rejected. Tickets would go off sale just by clicking around.
- Only specific tickets in the API, no quantity: rejected. In a rush, most buyers would click the first tickets and be refused.
- Wait for the lock instead of skipping it: rejected. Buyers would queue, and overlapping choices could deadlock.
