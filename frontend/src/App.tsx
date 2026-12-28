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
  const [chosen, setChosen] = useState<Choice | undefined>(order?.choice)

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
    if (!choosing || order || !chosen) return
    const free = tiers?.find((tier) => tier.id === chosen.tier)?.tickets
    const taken = chosen.tickets.filter((ticket) => !free?.some(({ id }) => id === ticket.id))
    if (!free || taken.length === 0) return
    setChosen({ ...chosen, tickets: chosen.tickets.filter((ticket) => !taken.includes(ticket)) })
    setNotice(`Just taken by someone else: ${taken.map((ticket) => ticket.label).join(', ')}`)
  }, [choosing, order, chosen, tiers, setNotice])

  const close = () => {
    setChosen(undefined)
    current.close()
  }

  const tier = tiers?.find((tier) => tier.id === choice?.tier)
  const quantity = choice?.tickets.length ?? 0
  const total = tier ? tier.priceCents * quantity : 0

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
        <p>Click the tickets you want. A booking covers one tier.</p>
      )}

      <div className="tiers">
        {tiers?.map((tier) => (
          <TierCard
            key={tier.id}
            tier={tier}
            choice={choice?.tier === tier.id ? choice : undefined}
            locked={order !== undefined}
            onChange={choosing ? setChosen : undefined}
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
            {tier && quantity > 0 && `${quantity} × ${tier.name} · `}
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
              disabled={action === 'reserve' || quantity === 0}
              onClick={() => choice && current.reserve(choice)}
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
