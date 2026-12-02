import { useCallback, useEffect, useRef, useState } from 'react'
import api from '../api/client'

export const POLL_MS = 60000

// useUnreadCount keeps the bell's unread number fresh: it asks the server
// every POLL_MS while the tab is visible, and at once when the tab comes
// back into view or the window regains focus. Hidden tabs don't poll.
// refresh() re-reads now (after marking things read); set(n) updates it
// locally without a request.
export function useUnreadCount() {
  const [count, setCount] = useState(0)
  const busy = useRef(false)

  const refresh = useCallback(async () => {
    if (busy.current) return
    busy.current = true
    try {
      const r = await api.get('/notifications/unread-count')
      setCount(Number(r.data?.count) || 0)
    } catch {
      // Keep the last known count; the next poll tries again.
    } finally {
      busy.current = false
    }
  }, [])

  useEffect(() => {
    let timer = null
    const visible = () => document.visibilityState !== 'hidden'
    const schedule = () => {
      clearInterval(timer)
      timer = visible() ? setInterval(refresh, POLL_MS) : null
    }
    const onShow = () => {
      if (visible()) refresh()
      schedule()
    }
    refresh()
    schedule()
    document.addEventListener('visibilitychange', onShow)
    window.addEventListener('focus', onShow)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', onShow)
      window.removeEventListener('focus', onShow)
    }
  }, [refresh])

  return { count, refresh, set: setCount }
}
