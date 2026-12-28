# Decisions and trade-offs

The main ones, with the alternatives that were rejected, are explained in the [decision records](adr/README.md).

| Decision | Why | Cost |
| --- | --- | --- |
| Postgres decides every booking | One source of truth for who owns a ticket | It carries all booking load |
| One row per ticket, not a counter per tier | Matches "the same ticket"; buyers do not compete for one counter row | More rows |
| Buyers click the tickets they want | They see exactly what they get | A clicked ticket can be taken before Reserve, most often in a rush. The API also accepts just a quantity, which avoids this |
| The UI allows one tier per booking | A simpler choice and total | Buying two tiers takes two bookings. The API still accepts several |
| `SKIP LOCKED` instead of waiting for locks | Buyers do not queue behind each other | Near the end, a buyer may see "sold out" just before another order rolls back. It can briefly undersell, never oversell |
| Reserve and pay are separate | Nobody is charged for tickets that are already gone, and the UI can show a countdown | Unpaid tickets are off sale for up to a minute |
| Expired holds are detected when read | No job has to run on time to free tickets | Every availability check needs the expiry condition, so it is defined once |
| All expiry checks use the database clock | Servers with different clocks cannot disagree | One small extra query |
| Each API server keeps the ticket list in memory for one second. No Redis | Everyone reads the same list, very often. A shared cache would save only a few queries per second and add a service to run | The list can be a second old; reserving never uses it |
| Refunds go through a transactional outbox | The refund is saved together with the failed booking, so a crash cannot lose it | A worker to run; refunds may be attempted twice, so the provider must accept a repeat |
| Outbox in Postgres, no message broker | One kind of event with one consumer | Up to a second of delay |
| GORM, with SQL migrations | Typed models that also support row locks. Migrations can be reviewed and reversed, unlike automatic ones | Models and tables are described twice |
| `looplab/fsm` for ticket states | Every allowed change is in one table | A dependency for four rules |
| Go standard library for HTTP | Its router covers all we need | Validation is written by hand |
| At most 10 tickets per tier per order | Limits bulk buying. My assumption, not in the brief | Large groups need several orders |

## Known limits

Mocked, as the brief allows. **Not safe for production:**

- **Users:** the API trusts the `X-User-Id` header, so anyone can act as anyone. It should come from a verified session.
- **Payments:** the client chooses whether payment succeeds. The result should come from the provider.

Left out to keep the scope small:

- **Hoarding:** one person can hold many tickets by reserving again and again without paying. Production needs a limit on open reservations per verified user, and rate limiting.
- **One concert, and every available ticket is listed at once.** A large venue needs an `events` table and a paginated list.
- **No reconciliation with the payment provider.** Refunds are retried until they succeed, but production also needs a scheduled job that compares bookings with the provider's own records.
- **No metrics or tracing**, only logs.
