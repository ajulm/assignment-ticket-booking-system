import { type Ticket, type Tier } from './api'
import { formatCents } from './format'

// The API allows at most 10 tickets per tier in one order.
const MAX_PER_TIER = 10

type Props = {
  tier: Tier
  /** The tickets the buyer has chosen in this tier. */
  selected: Ticket[]
  locked: boolean
  /** Left out while there is a booking. Then the tickets are only listed. */
  onChange?: (selected: Ticket[]) => void
}

export function TierCard({ tier, selected, locked, onChange }: Props) {
  const isSelected = (ticket: Ticket) => selected.some((other) => other.id === ticket.id)
  const toggle = (ticket: Ticket) =>
    onChange?.(
      isSelected(ticket)
        ? selected.filter((other) => other.id !== ticket.id)
        : [...selected, ticket],
    )

  return (
    <section className={selected.length > 0 && onChange ? 'card selected' : 'card'} aria-label={tier.name}>
      <h2>
        {tier.name} <span className="price">{formatCents(tier.priceCents)}</span>
      </h2>
      <p className="available">{tier.available === 0 ? 'Sold out' : `${tier.available} available`}</p>
      <ul className="tickets" tabIndex={0} aria-label={`Available ${tier.name} tickets`}>
        {tier.tickets.map((ticket) => (
          <li key={ticket.id}>
            {onChange ? (
              <button
                type="button"
                aria-pressed={isSelected(ticket)}
                disabled={locked || (selected.length >= MAX_PER_TIER && !isSelected(ticket))}
                onClick={() => toggle(ticket)}
              >
                {ticket.label}
              </button>
            ) : (
              ticket.label
            )}
          </li>
        ))}
      </ul>
    </section>
  )
}
