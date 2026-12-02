import { useCallback, useRef, useState } from 'react'
import api from '../api/client'

const PAGE = 50
const MAX = 200

const withQuery = (path, params) => {
  const q = new URLSearchParams(params).toString()
  return q ? `${path}${path.includes('?') ? '&' : '?'}${q}` : path
}

// usePagedList reads a cursor-paginated list endpoint (/debts, /projects).
// The server returns a page as a plain array and, when there is more, an
// X-Next-Cursor header; loadMore() appends the next page.
//
// load() refreshes after an edit. It re-reads as many rows as are already on
// screen (up to the server's max of 200), so saving something on page three
// doesn't snap the list back to the first 50.
export function usePagedList(path) {
  const [items, setItems] = useState([])
  const [cursor, setCursor] = useState(null)
  const [loadError, setLoadError] = useState(false)
  const [loadingMore, setLoadingMore] = useState(false)
  const shown = useRef(0)

  const load = useCallback(() => {
    const limit = Math.min(Math.max(shown.current, PAGE), MAX)
    return api.get(withQuery(path, limit === PAGE ? {} : { limit }))
      .then(r => {
        shown.current = r.data.length
        setItems(r.data)
        setCursor(r.headers?.['x-next-cursor'] || null)
        setLoadError(false)
      })
      .catch(() => setLoadError(true))
  }, [path])

  const loadMore = useCallback(async () => {
    if (!cursor || loadingMore) return
    setLoadingMore(true)
    try {
      const r = await api.get(withQuery(path, { cursor }))
      setItems(prev => {
        const seen = new Set(prev.map(x => x.id))
        const next = [...prev, ...r.data.filter(x => !seen.has(x.id))]
        shown.current = next.length
        return next
      })
      setCursor(r.headers?.['x-next-cursor'] || null)
      return true
    } catch {
      return false
    } finally {
      setLoadingMore(false)
    }
  }, [path, cursor, loadingMore])

  return { items, setItems, load, loadMore, hasMore: !!cursor, loadingMore, loadError }
}
