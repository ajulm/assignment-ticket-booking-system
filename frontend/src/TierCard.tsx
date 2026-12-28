import type { Tier } from './api'
import { formatCents } from './format'

// The API allows at most 10 tickets per tier in one order.
const MAX_PER_TIER = 10

type Props = {
  tier: Tier
  quantity: number
  locked: boolean
  /** Left out while there is a booking, which hides the quantity buttons. */
  onChange?: (quantity: number) => void
}

export function TierCard({ tier, quantity, locked, onChange }: Props) {
  return (
    <section className="card" aria-label={tier.name}>
      <h2>
        {tier.name} <span className="price">{formatCents(tier.priceCents)}</span>
      </h2>
      <p className="available">{tier.available === 0 ? 'Sold out' : `${tier.available} available`}</p>
      <ul className="tickets" tabIndex={0} aria-label={`Available ${tier.name} tickets`}>
        {tier.tickets.map((ticket) => (
          <li key={ticket.id}>{ticket.label}</li>
        ))}
      </ul>
      {onChange && (
        <div className="stepper">
          <button
            type="button"
            aria-label={`Remove one ${tier.name} ticket`}
            disabled={locked || quantity === 0}
            onClick={() => onChange(quantity - 1)}
          >
            −
          </button>
          <output aria-label={`${tier.name} quantity`}>{quantity}</output>
          <button
            type="button"
            aria-label={`Add one ${tier.name} ticket`}
            disabled={locked || quantity >= Math.min(MAX_PER_TIER, tier.available)}
            onClick={() => onChange(quantity + 1)}
          >
            +
          </button>
        </div>
      )}
      {onChange && !locked && quantity > tier.available && (
        <p className="warning">Only {tier.available} left. Please choose fewer.</p>
      )}
    </section>
  )
}
