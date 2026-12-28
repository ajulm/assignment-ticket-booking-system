import { useEffect, useState } from 'react'
import { userId, type Items } from './api'
import { BookingPanel } from './BookingPanel'
import { formatCents } from './format'
import { TierCard } from './TierCard'
import { useBooking } from './useBooking'
import { useTickets } from './useTickets'

export function App() {
  const { tiers, failed, refresh } = useTickets()
  const current = useBooking()
  const { order, booking, loading, action, notice } = current
  const [chosen, setChosen] = useState<Items>(order?.items ?? {})

  // While the result of an order is unknown, show exactly what was ordered.
  const items = order?.items ?? chosen
  const status = booking?.status

  // The API caches the list for a second, so an immediate refresh could still show
  // the old numbers.
  useEffect(() => {
    const timer = setTimeout(refresh, 1000)
    return () => clearTimeout(timer)
  }, [status, notice, refresh])

  const close = () => {
    if (status === 'confirmed') setChosen({})
    current.close()
  }

  const total = tiers?.reduce((sum, tier) => sum + tier.priceCents * (items[tier.id] ?? 0), 0) ?? 0
  const enough = tiers?.every((tier) => (items[tier.id] ?? 0) <= tier.available)
  const choosing = !booking && !loading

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

      <div className="tiers">
        {tiers?.map((tier) => (
          <TierCard
            key={tier.id}
            tier={tier}
            quantity={items[tier.id] ?? 0}
            locked={order !== undefined}
            onChange={
              choosing
                ? (quantity) => setChosen((previous) => ({ ...previous, [tier.id]: quantity }))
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
              disabled={action === 'reserve' || total === 0 || !enough}
              onClick={() =>
                current.reserve(Object.fromEntries(Object.entries(items).filter(([, n]) => n > 0)))
              }
            >
              {action === 'reserve' ? 'Reserving…' : 'Reserve'}
            </button>
          )}
        </div>
      )}
    </main>
  )
}
