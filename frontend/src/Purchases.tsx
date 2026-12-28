import type { Booking, Tier } from './api'
import { formatCents } from './format'

export function Purchases({ purchases, tiers }: { purchases: Booking[]; tiers: Tier[] }) {
  if (purchases.length === 0) return null
  return (
    <section className="panel purchases" aria-label="Your tickets">
      <h2>Your tickets</h2>
      {purchases.map((booking) => (
        <div key={booking.id} className="purchase">
          <strong>
            {tiers.filter((tier) => booking.items[tier.id]).map((tier) => tier.name).join(', ')}
          </strong>
          <ul className="tickets">
            {booking.tickets.map((label) => (
              <li key={label}>{label}</li>
            ))}
          </ul>
          <span>{formatCents(booking.totalCents)}</span>
        </div>
      ))}
    </section>
  )
}
