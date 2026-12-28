import { useCallback, useEffect, useRef, useState } from 'react'
import * as api from './api'
import type { Booking, Choice } from './api'

/** An order whose result is not known yet. */
type Order = { key: string; choice: Choice; sentAt: number }

/** What survives a page reload. */
type Saved = { order?: Order; bookingId?: string }

const STORAGE_KEY = 'booking'
const POLL_MS = 1000

// The server holds tickets for 60 seconds. After that, sending an order again would
// not recover its reservation.
const RESEND_LIMIT_MS = 60_000

// The countdown runs two seconds longer than the hold, so when it reaches zero the
// tickets really are free again.
const EXTRA_SECONDS = 2

const LOST = 'We lost the connection. Please try again.'

/** Runs one booking at a time: reserve, pay, cancel, and recovery after a failure. */
export function useBooking() {
  const [saved, setSaved] = useState(load)
  const [booking, setBooking] = useState<Booking>()
  const [deadline, setDeadline] = useState<number>()
  const [action, setAction] = useState<'reserve' | 'pay' | 'cancel'>()
  const [notice, setNotice] = useState('')
  const secondsLeft = useSecondsLeft(deadline)

  // Only the answer to the latest request counts. Otherwise a slow read could put an
  // old status back on the screen.
  const latest = useRef(0)
  const acting = useRef(false)

  const save = useCallback((next: Saved) => {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify(next))
    setSaved(next)
  }, [])

  const show = useCallback((next: Booking) => {
    setBooking(next)
    setDeadline(
      next.expiresInSeconds === undefined
        ? undefined
        : Date.now() + (next.expiresInSeconds + EXTRA_SECONDS) * 1000,
    )
  }, [])

  const reset = useCallback((message = '') => {
    latest.current++
    acting.current = false
    setAction(undefined)
    setBooking(undefined)
    setDeadline(undefined)
    setNotice(message)
    save({})
  }, [save])

  const act = useCallback(async (
    name: 'reserve' | 'pay' | 'cancel',
    send: () => Promise<Booking>,
    onError: (error: unknown) => void,
  ) => {
    const id = ++latest.current
    acting.current = true
    setAction(name)
    setNotice('')
    try {
      const result = await send()
      if (id !== latest.current) return
      save({ bookingId: result.id })
      show(result)
    } catch (error) {
      if (id !== latest.current) return
      onError(error)
    }
    acting.current = false
    setAction(undefined)
  }, [save, show])

  const sendOrder = useCallback((order: Order) => {
    // Saved before sending: if the answer gets lost, the same key finds the booking.
    save({ order })
    return act('reserve', () => api.reserve(order.key, order.choice), (error) => {
      if (error instanceof api.RefusedError) reset(error.message)
      else setNotice('We could not confirm your reservation. It may or may not have gone through.')
    })
  }, [act, reset, save])

  const { order, bookingId } = saved

  const refresh = useCallback(async () => {
    if (!bookingId || acting.current) return
    const id = ++latest.current
    try {
      const result = await api.getBooking(bookingId)
      if (id === latest.current) show(result)
    } catch (error) {
      if (id !== latest.current) return
      if (error instanceof api.RefusedError) reset('This booking no longer exists.')
      // Otherwise keep what is shown. The next read may work.
    }
  }, [bookingId, reset, show])

  // For pay and cancel: if the answer is lost, ask what happened.
  const change = (name: 'pay' | 'cancel', send: (id: string) => Promise<Booking>) => {
    if (!bookingId) return
    void act(
      name,
      () => send(bookingId).catch(async (error) => {
        if (error instanceof api.RefusedError) throw error
        const result = await api.getBooking(bookingId)
        if (result.status === 'pending') setNotice(LOST) // it did not go through
        return result
      }),
      (error) => {
        if (error instanceof api.RefusedError) reset(error.message)
        else setNotice(LOST)
      },
    )
  }

  // After a reload: send an unanswered order again, unless it is too old.
  useEffect(() => {
    const { order } = load()
    if (!order) return
    if (Date.now() - order.sentAt < RESEND_LIMIT_MS) void sendOrder(order)
    else reset()
  }, [reset, sendOrder])

  // Read the booking until there is nothing left to wait for.
  const waiting =
    bookingId !== undefined && (!booking || booking.status === 'paying' || secondsLeft === 0)
  useEffect(() => {
    if (!waiting) return
    let stopped = false
    void (async () => {
      while (!stopped) {
        await refresh()
        await new Promise((resolve) => setTimeout(resolve, POLL_MS))
      }
    })()
    return () => {
      stopped = true
    }
  }, [waiting, refresh])

  const status = booking?.status
  useEffect(() => {
    if (status !== 'pending') return
    const onVisible = () => {
      if (!document.hidden) void refresh()
    }
    document.addEventListener('visibilitychange', onVisible)
    return () => document.removeEventListener('visibilitychange', onVisible)
  }, [status, refresh])

  return {
    order,
    booking,
    loading: bookingId !== undefined && !booking,
    action,
    notice,
    setNotice,
    secondsLeft,
    reserve: (choice: Choice) =>
      void sendOrder({ key: crypto.randomUUID(), choice, sentAt: Date.now() }),
    retry: () => {
      if (order) void sendOrder(order)
    },
    startOver: () => reset('Your last order may keep its tickets reserved for up to a minute.'),
    pay: (outcome: 'success' | 'failure') => change('pay', (id) => api.pay(id, outcome)),
    cancel: () => change('cancel', api.cancel),
    close: () => reset(),
  }
}

function load(): Saved {
  return JSON.parse(sessionStorage.getItem(STORAGE_KEY) ?? '{}')
}

/** Calculated from the deadline, because browsers slow down timers in background tabs. */
function useSecondsLeft(deadline: number | undefined) {
  const [, tick] = useState(0)
  useEffect(() => {
    if (deadline === undefined) return
    const timer = setInterval(() => tick((n) => n + 1), 250)
    return () => clearInterval(timer)
  }, [deadline])
  return deadline === undefined ? undefined : Math.max(0, Math.ceil((deadline - Date.now()) / 1000))
}
