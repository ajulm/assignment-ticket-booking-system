import { useCallback, useEffect, useRef, useState } from 'react'
import { getTickets, type Tier } from './api'

const REFRESH_MS = 5000

/** Loads the ticket list and keeps it fresh while the tab is visible. */
export function useTickets() {
  const [tiers, setTiers] = useState<Tier[]>()
  const [failed, setFailed] = useState(false)
  const sent = useRef(0)
  const shown = useRef(0)

  const refresh = useCallback(async () => {
    const id = ++sent.current
    const result = await getTickets().catch(() => undefined)
    if (id < shown.current) return // a newer answer has already arrived
    shown.current = id
    if (result) setTiers(result)
    setFailed(!result)
  }, [])

  useEffect(() => {
    const refreshIfVisible = () => {
      if (!document.hidden) void refresh()
    }
    void refresh()
    const timer = setInterval(refreshIfVisible, REFRESH_MS)
    document.addEventListener('visibilitychange', refreshIfVisible)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', refreshIfVisible)
    }
  }, [refresh])

  return { tiers, failed, refresh }
}
