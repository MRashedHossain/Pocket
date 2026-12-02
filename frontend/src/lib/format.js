// Shared display formatting. Money is whole units (taka) as stored by the API.

export const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December']
// Name kept from the plan; same list.
export const mNames = MONTHS

// fmtMoney(1250, '৳') -> "৳1,250"; negatives get a real minus: "−৳300".
export function fmtMoney(n, symbol = '৳') {
  const v = Math.round(Number(n) || 0)
  return (v < 0 ? '−' : '') + symbol + Math.abs(v).toLocaleString('en-US')
}

// "2026-08-23" -> "23 August 2026".
export function fmtDate(iso) {
  if (!iso) return ''
  const [y, m, d] = iso.split('-')
  if (!y || !m || !d) return ''
  return `${Number(d)} ${MONTHS[Number(m) - 1] || m} ${y}`
}

// "2026-08-23" -> "Aug 23"; "2026-08" -> "Aug".
export function fmtShort(iso) {
  if (!iso) return ''
  const [, m, d] = iso.split('-')
  const mon = MONTHS[Number(m) - 1]?.slice(0, 3) || ''
  return d ? `${mon} ${Number(d)}` : mon
}

// "2026-08" -> "August 2026".
export function fmtMonth(ym) {
  if (!ym) return ''
  const [y, m] = ym.split('-')
  return `${MONTHS[Number(m) - 1] || m} ${y}`
}

// The server's error message, or a fallback.
export const errMsg = (err, fallback) => err?.response?.data?.error?.message || fallback

// "just now", "5 min ago", "3 h ago", "2 d ago"; older than a week: the date.
export function fmtAgo(iso, now = Date.now()) {
  const t = Date.parse(iso)
  if (Number.isNaN(t)) return ''
  const s = Math.max(0, Math.round((now - t) / 1000))
  if (s < 60) return 'just now'
  if (s < 3600) return `${Math.floor(s / 60)} min ago`
  if (s < 86400) return `${Math.floor(s / 3600)} h ago`
  if (s < 7 * 86400) return `${Math.floor(s / 86400)} d ago`
  const d = new Date(t)
  return fmtDate(`${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`)
}
