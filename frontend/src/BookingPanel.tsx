import { useEffect, useRef } from 'react'
import type { Booking, Tier } from './api'
import { formatCents, formatSeconds } from './format'

type Props = {
  booking: Booking
  tiers: Tier[]
  action?: 'reserve' | 'pay' | 'cancel'
  secondsLeft?: number
  onPay: (outcome: 'success' | 'failure') => void
  onCancel: () => void
  onClose: () => void
}

const TITLES = {
  pending: 'Tickets reserved',
  paying: 'Payment in progress',
  confirmed: 'Booking confirmed',
  declined: 'Payment failed',
  cancelled: 'Booking cancelled',
  expired: 'Reservation expired',
}

// The API does not say whether a charge was made before the booking failed.
const REFUND = 'If you were charged, you will be refunded.'

const DETAILS = {
  pending: '',
  paying: 'Please wait. You can safely reload this page.',
  confirmed: 'Enjoy the concert!',
  declined: `Your tickets were released. ${REFUND}`,
  cancelled: 'Your tickets were released.',
  expired: `Your tickets are no longer reserved. ${REFUND}`,
}

export function BookingPanel(props: Props) {
  const { booking, tiers, action, secondsLeft, onPay, onCancel, onClose } = props
  const status = action === 'pay' ? 'paying' : booking.status

  // Moves keyboard and screen reader users to the new status. The buttons they last
  // used may be gone.
  const heading = useRef<HTMLHeadingElement>(null)
  useEffect(() => heading.current?.focus(), [status])

  const quantities = tiers
    .filter((tier) => booking.items[tier.id])
    .map((tier) => `${booking.items[tier.id]} × ${tier.name}`)
  const blocked = action !== undefined || secondsLeft === 0

  return (
    <section className={`panel ${status}`} aria-label="Your booking">
      <h2 ref={heading} tabIndex={-1}>
        {TITLES[status]}
      </h2>
      {DETAILS[status] && <p>{DETAILS[status]}</p>}
      <p>
        {quantities.join(', ')} · <strong>{formatCents(booking.totalCents)}</strong>
      </p>
      {booking.tickets.length > 0 && (
        <ul className="tickets" aria-label="Your tickets">
          {booking.tickets.map((label) => (
            <li key={label}>{label}</li>
          ))}
        </ul>
      )}

      {status === 'pending' && secondsLeft !== undefined && (
        <>
          <p>
            Time left to pay: <strong role="timer">{formatSeconds(secondsLeft)}</strong>
          </p>
          <div className="actions">
            <button type="button" className="primary" disabled={blocked} onClick={() => onPay('success')}>
              Pay {formatCents(booking.totalCents)}
            </button>
            <button type="button" disabled={blocked} onClick={() => onPay('failure')}>
              Simulate declined payment
            </button>
            <button type="button" disabled={blocked} onClick={onCancel}>
              Cancel
            </button>
          </div>
        </>
      )}
      {status !== 'pending' && status !== 'paying' && (
        <button type="button" className="primary" onClick={onClose}>
          {status === 'confirmed' ? 'Book more' : 'Choose again'}
        </button>
      )}
    </section>
  )
}
