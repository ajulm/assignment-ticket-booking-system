# Preventing double-booking

Every physical ticket is one database row with one owner. Its status can only change in these ways:

```mermaid
stateDiagram-v2
  [*] --> available
  available --> held: hold
  held --> sold: confirm
  held --> available: release
  held --> available: expire
  sold --> [*]
```

The state machine rejects illegal changes, but it cannot stop a race: two buyers could both read `available` at the same moment. **Row locks decide who wins:**

```sql
SELECT * FROM tickets
WHERE tier_id = $1
  AND (status = 'available' OR (status = 'held' AND hold_expires_at < now()))
ORDER BY id LIMIT $2
FOR UPDATE SKIP LOCKED
```

`FOR UPDATE` locks the chosen rows, so no other buyer can claim them. `SKIP LOCKED` lets other buyers take the next free tickets instead of waiting. If there are too few, the whole order is rolled back.

Tickets the buyer clicked are locked by the same query with `AND id IN (...)`. If one of them is missing from the result, someone else has it or is just claiming it, and the whole order is refused.

A booking uses three short transactions. None is open while the buyer thinks or pays:

1. **Reserve:** save the booking and hold its tickets for 60 seconds.
2. **Start payment:** check that the booking still owns every ticket, then extend the hold by 30 seconds. Then charge, outside any transaction.
3. **Finalize:** turn the hold into a sale, or release the tickets.

| Situation | What happens |
| --- | --- |
| Two buyers want the last ticket | One locks it, the other gets 409 |
| Double click or network retry when reserving | A unique constraint on user and idempotency key allows one booking; both get the same one |
| Double click on Pay | Only the request that changes the booking to `paying` charges |
| Cancel and Pay at the same time | Both lock the booking first, so exactly one wins |
| Many buyers click the same ticket | One gets it, the others get 409 `ticket_taken` |
| One tier of an order is sold out | Nothing is reserved |
| Buyer closes the tab while paying | The payment is still completed and recorded |
| Payment provider does not answer | Tickets are released and a refund is requested, since the buyer may have been charged |
| Server dies during payment | The hold runs out, and the worker requests a refund |

**How this was checked:** tests run against real Postgres with Go's race detector. They include 100 buyers for 10 tickets, 50 buyers who click the same ticket, 20 simultaneous payments for one booking, and paying at the moment a hold expires. Removing the ticket lock, the booking lock or the ownership check makes tests fail. I also ran two API servers on one database with 200 buyers for the last 18 VIP tickets: exactly 18 were sold.
