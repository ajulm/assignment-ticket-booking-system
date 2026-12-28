import { useEffect, useState } from 'react'
import { userId, type Choice } from './api'
import { BookingPanel } from './BookingPanel'
import { formatCents } from './format'
import { Purchases } from './Purchases'
import { TierCard } from './TierCard'
import { useBooking } from './useBooking'
import { usePurchases } from './usePurchases'
import { useTickets } from './useTickets'

export function App() {
  const { tiers, failed, refresh } = useTickets()
  const current = useBooking()
  const { order, booking, loading, action, notice, setNotice } = current
  const purchases = usePurchases(booking)
  const [chosen, setChosen] = useState<Choice>(order?.choice ?? {})

  // While the result of an order is unknown, show exactly what was ordered.
  const choice = order?.choice ?? chosen
  const status = booking?.status

  // The API caches the list for a second, so an immediate refresh could still show
  // the old numbers.
  useEffect(() => {
    const timer = setTimeout(refresh, 1000)
    return () => clearTimeout(timer)
  }, [status, notice, refresh])

  const choosing = !booking && !loading

  // Someone else may take a chosen ticket at any time.
  useEffect(() => {
    if (!choosing || order || !tiers) return
    const free = new Set(tiers.flatMap((tier) => tier.tickets.map(({ id }) => id)))
    const taken = Object.values(chosen).flat().filter(({ id }) => !free.has(id))
    if (taken.length === 0) return
    setChosen(
      Object.fromEntries(
        Object.entries(chosen).map(([tier, tickets]) => [tier, tickets.filter(({ id }) => free.has(id))]),
      ),
    )
    setNotice(`Just taken by someone else: ${taken.map((ticket) => ticket.label).join(', ')}`)
  }, [choosing, order, chosen, tiers, setNotice])

  const close = () => {
    setChosen({})
    current.close()
  }

  const lines = (tiers ?? [])
    .map((tier) => ({ tier, quantity: choice[tier.id]?.length ?? 0 }))
    .filter(({ quantity }) => quantity > 0)
  const summary = lines.map(({ tier, quantity }) => `${quantity} × ${tier.name}`).join(', ')
  const total = lines.reduce((sum, { tier, quantity }) => sum + tier.priceCents * quantity, 0)

  return (
    <main>
      <header>
        <h1>Concert Tickets</h1>
        <p>You are: {userId}</p>
      </header>

      {failed && (
        <p className="warning" role="alert">
          Could not load the latest tickets. Trying again…
        </p>
      )}
      {!tiers && !failed && <p>Loading tickets…</p>}

      {choosing && tiers && (
        <p>Click the tickets you want.</p>
      )}

      <div className="tiers">
        {tiers?.map((tier) => (
          <TierCard
            key={tier.id}
            tier={tier}
            selected={choice[tier.id] ?? []}
            locked={order !== undefined}
            onChange={
              choosing
                ? (selected) => setChosen((previous) => ({ ...previous, [tier.id]: selected }))
                : undefined
            }
          />
        ))}
      </div>

      <p className="notice" role="status">
        {notice}
      </p>

      {loading && <p>Loading your booking…</p>}
      {booking && (
        <BookingPanel
          booking={booking}
          tiers={tiers ?? []}
          action={action}
          secondsLeft={current.secondsLeft}
          onPay={current.pay}
          onCancel={current.cancel}
          onClose={close}
        />
      )}
      {choosing && tiers && (
        <div className="panel checkout">
          <p>
            {summary && `${summary} · `}
            Total <strong>{formatCents(total)}</strong>
          </p>
          {order && action !== 'reserve' ? (
            <div className="actions">
              <button type="button" className="primary" onClick={current.retry}>
                Try again
              </button>
              <button type="button" onClick={current.startOver}>
                Start over
              </button>
            </div>
          ) : (
            <button
              type="button"
              className="primary"
              disabled={action === 'reserve' || lines.length === 0}
              onClick={() => current.reserve(choice)}
            >
              {action === 'reserve' ? 'Reserving…' : 'Reserve'}
            </button>
          )}
        </div>
      )}

      <Purchases purchases={purchases} tiers={tiers ?? []} />
    </main>
  )
}
