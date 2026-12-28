import { useEffect, useState } from 'react'
import type { Booking } from './api'

const STORAGE_KEY = 'purchases'

/**
 * Collects the buyer's confirmed bookings. Kept in the tab, like the mocked user ID.
 * With real users, this list should come from the API.
 */
export function usePurchases(booking: Booking | undefined) {
  const [purchases, setPurchases] = useState<Booking[]>(() =>
    JSON.parse(sessionStorage.getItem(STORAGE_KEY) ?? '[]'),
  )

  useEffect(() => {
    if (booking?.status !== 'confirmed') return
    // After a reload, the same confirmed booking is shown again.
    setPurchases((previous) =>
      previous.some(({ id }) => id === booking.id) ? previous : [...previous, booking],
    )
  }, [booking])

  useEffect(() => sessionStorage.setItem(STORAGE_KEY, JSON.stringify(purchases)), [purchases])

  return purchases
}
