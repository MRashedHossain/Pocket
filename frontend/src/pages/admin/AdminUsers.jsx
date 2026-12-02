import { useCallback, useEffect, useRef, useState } from 'react'
import api from '../../api/client'
import { usePagedList } from '../../lib/usePagedList'
import { fmtAgo, fmtDate } from '../../lib/format'
import { useAuth } from '../../contexts/AuthContext'
import { useToast } from '../../components/Toast'
import Modal from '../../components/Modal'
import LoadMore from '../../components/LoadMore'
import LoadError from '../../components/LoadError'
import { RowAction } from '../../components/RowActions'
import { AdminHeader, MessageFields, messageReady } from './shared'

// Admin: who uses Pocket. Account data only (decision D6): no amounts,
// categories or notes ever reach this page.

const STATUSES = [
  { value: 'active', label: 'Active' },
  { value: 'inactive', label: 'Inactive' },
  { value: 'blocked', label: 'Blocked' },
  { value: 'all', label: 'All' },
]

const CHIP = {
  active: { label: 'Active', className: 'pill pill-ok' },
  inactive: { label: 'Inactive', className: 'pill pill-mute' },
  blocked: { label: 'Blocked', className: 'pill pill-danger' },
}

// Search waits for a pause in typing, and needs 2 characters (the server's minimum).
export function useDebounced(value, ms = 300) {
  const [v, setV] = useState(value)
  useEffect(() => {
    const id = setTimeout(() => setV(value), ms)
    return () => clearTimeout(id)
  }, [value, ms])
  return v
}

export function listPath(status, q) {
  const p = new URLSearchParams({ status })
  const term = q.trim()
  if (term.length >= 2) p.set('q', term)
  return `/admin/users?${p}`
}

// The API returns a path unless PUBLIC_URL is set on the server.
export const absoluteUrl = url => (url.startsWith('/') ? window.location.origin + url : url)

function StatCard({ label, value, bg, ink }) {
  return (
    <div className="admin-stat" style={{ background: bg }}>
      <div className="admin-stat-label" style={{ color: ink }}>{label}</div>
      <div className="figure">{value ?? '–'}</div>
    </div>
  )
}

function StatusChip({ u }) {
  const chip = CHIP[u.status] || CHIP.inactive
  return (
    <span className="chip-row">
      <span className={chip.className}>{chip.label}</span>
      {u.role === 'admin' && <span className="pill pill-violet">Admin</span>}
      {u.resetPending && <span className="pill pill-amber" title="A reset link was made and not used yet">Must reset</span>}
    </span>
  )
}

function BlockDialog({ user, onClose, onBlocked }) {
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const submit = async e => {
    e.preventDefault()
    if (busy) return
    setBusy(true)
    setError('')
    try {
      const r = await api.post(`/admin/users/${user.id}/block`, { reason: reason.trim() })
      onBlocked(r.data)
    } catch (err) {
      setError(err.response?.data?.error?.message || 'Could not block this account')
      setBusy(false)
    }
  }
  return (
    <Modal title={`Block ${user.name}?`} onClose={onClose} role="alertdialog" describedBy="block-help">
      <form onSubmit={submit} className="stack">
        <p id="block-help" className="muted-15">
          They are signed out everywhere at once and can’t sign in until you unblock them.
        </p>
        <div>
          <label className="lbl" htmlFor="block-reason">Reason (kept in the audit log)</label>
          <textarea id="block-reason" className="inp" rows={3} maxLength={200} required
            value={reason} onChange={e => setReason(e.target.value)} placeholder="Spam, fraud, asked to close…" />
        </div>
        {error && <div className="form-error" role="alert">{error}</div>}
        <div className="actions-end">
          <button type="button" className="btn-ghost" onClick={onClose}>Cancel</button>
          <button type="submit" className="btn-danger" disabled={busy || !reason.trim()}>{busy ? 'Blocking…' : 'Block'}</button>
        </div>
      </form>
    </Modal>
  )
}

// ResetDialog shows a new link to copy, or (when the server can send email)
// first asks whether to email it or copy it.
function ResetDialog({ user, result: initial, onClose, onMade }) {
  const [result, setResult] = useState(initial)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [copied, setCopied] = useState(false)
  const inputRef = useRef(null)

  const make = async delivery => {
    setBusy(true)
    setError('')
    try {
      const r = await api.post(`/admin/users/${user.id}/reset-password`, { delivery })
      setResult(r.data)
      onMade()
    } catch (err) {
      setError(err.response?.data?.error?.message || 'Could not make a reset link')
    } finally {
      setBusy(false)
    }
  }
  const copy = async url => {
    try {
      await navigator.clipboard.writeText(url)
      setCopied(true)
    } catch {
      inputRef.current?.select() // no clipboard access: select it for Ctrl+C
    }
  }
  const expires = result && `Expires in 24 h (${new Date(result.expiresAt).toLocaleString()}).`

  return (
    <Modal title={`Reset password for ${user.name}`} onClose={onClose} describedBy="reset-help">
      <div className="stack">
        {!result ? (
          <>
            <p id="reset-help" className="muted-15">
              Make a one-time link {user.name} can use to choose a new password. It expires in 24 h.
            </p>
            {error && <div className="form-error" role="alert">{error}</div>}
            <div className="actions-end">
              <button type="button" className="btn-ghost" onClick={() => make('copy')} disabled={busy}>Copy link</button>
              <button type="button" className="btn-violet" onClick={() => make('email')} disabled={busy}>
                {busy ? 'Working…' : `Email it to ${user.name}`}
              </button>
            </div>
          </>
        ) : result.emailed ? (
          <>
            <p id="reset-help" className="muted-15" role="status">
              Sent to {result.sentTo}. The link works once. {expires}
            </p>
            <div className="actions-end">
              <button type="button" className="btn-violet" onClick={onClose}>Done</button>
            </div>
          </>
        ) : (
          <>
            <p id="reset-help" className="muted-15">
              Send this link to {user.name} privately (chat or phone). It works once and expires in 24 h.
              It is shown only now.
            </p>
            <div className="row-8">
              <label className="sr-only" htmlFor="reset-url">Reset link</label>
              <input id="reset-url" ref={inputRef} className="inp" readOnly value={absoluteUrl(result.resetUrl)} onFocus={e => e.target.select()} />
              <button type="button" className="btn-violet" onClick={() => copy(absoluteUrl(result.resetUrl))}>{copied ? 'Copied' : 'Copy'}</button>
            </div>
            <p className="muted text-sm" role="status">{copied ? 'Link copied.' : expires}</p>
            <div className="actions-end">
              <button type="button" className="btn-ghost" onClick={onClose}>Done</button>
            </div>
          </>
        )}
      </div>
    </Modal>
  )
}

function SendDialog({ user, onClose, onSent }) {
  const [msg, setMsg] = useState({ title: '', body: '', link: '' })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const submit = async e => {
    e.preventDefault()
    if (busy || !messageReady(msg)) return
    setBusy(true)
    setError('')
    try {
      await api.post(`/admin/users/${user.id}/notifications`, { title: msg.title.trim(), body: msg.body.trim(), link: msg.link })
      onSent()
    } catch (err) {
      setError(err.response?.data?.error?.message || 'Could not send the message')
      setBusy(false)
    }
  }
  return (
    <Modal title={`Message ${user.name}`} onClose={onClose} describedBy="send-help">
      <form onSubmit={submit} className="stack">
        <p id="send-help" className="muted-15">It appears in their bell and, if they turned it on, on their devices.</p>
        <MessageFields msg={msg} setMsg={setMsg} idPrefix="send" />
        {error && <div className="form-error" role="alert">{error}</div>}
        <div className="actions-end">
          <button type="button" className="btn-ghost" onClick={onClose}>Cancel</button>
          <button type="submit" className="btn-violet" disabled={busy || !messageReady(msg)}>{busy ? 'Sending…' : 'Send'}</button>
        </div>
      </form>
    </Modal>
  )
}

export default function AdminUsers() {
  const { user: me } = useAuth()
  const toast = useToast()
  const [stats, setStats] = useState(null)
  const [status, setStatus] = useState('active')
  const [search, setSearch] = useState('')
  const q = useDebounced(search)
  const { items, setItems, load, loadMore, hasMore, loadingMore, loadError } = usePagedList(listPath(status, q))
  const [loaded, setLoaded] = useState(false)
  const [blocking, setBlocking] = useState(null)
  const [reset, setReset] = useState(null) // { user, result }
  const [sending, setSending] = useState(null)
  const [features, setFeatures] = useState({ mail: false, push: false })
  useEffect(() => { api.get('/admin/config').then(r => setFeatures(r.data)).catch(() => {}) }, [])

  const loadStats = useCallback(() => api.get('/admin/stats').then(r => setStats(r.data)).catch(() => {}), [])
  useEffect(() => { loadStats() }, [loadStats])
  useEffect(() => { load().finally(() => setLoaded(true)) }, [load])

  const replace = u => setItems(list => list.map(x => (x.id === u.id ? u : x)))

  const unblock = async u => {
    try {
      const r = await api.post(`/admin/users/${u.id}/unblock`)
      replace(r.data)
      loadStats()
      toast.success(`${u.name} can sign in again`)
    } catch {
      toast.error('Could not unblock this account')
    }
  }

  const onBlocked = u => {
    setBlocking(null)
    replace(u)
    loadStats()
    toast.success(`${u.name} is blocked`, { action: { label: 'Undo', onClick: () => unblock(u) } })
  }

  const makeResetLink = async u => {
    // With email set up, the dialog asks first; otherwise the link is made now.
    if (features.mail) { setReset({ user: u, result: null }); return }
    try {
      const r = await api.post(`/admin/users/${u.id}/reset-password`)
      replace({ ...u, resetPending: true })
      setReset({ user: u, result: r.data })
    } catch {
      toast.error('Could not make a reset link')
    }
  }

  const short = search.trim().length === 1

  return (
    <div className="stack">
      <AdminHeader sub="People using Pocket. Account details only, never their money." />

      <div className="stat-grid" aria-label="User counts" role="group">
        <StatCard label="Users" value={stats?.totalUsers} bg="#eae1ff" ink="#54407f" />
        <StatCard label="Active" value={stats?.activeUsers} bg="#dcf7ea" ink="#0b6b52" />
        <StatCard label="Blocked" value={stats?.blockedUsers} bg="#ffe3dc" ink="#9c3a22" />
        <StatCard label="New this week" value={stats?.newThisWeek} bg="#fff1cc" ink="#7a5300" />
      </div>

      <div className="admin-toolbar">
        <div className="admin-search">
          <label className="sr-only" htmlFor="admin-q">Search by name or email</label>
          <input id="admin-q" className="inp" type="search" placeholder="Search name or email" autoComplete="off"
            value={search} onChange={e => setSearch(e.target.value)} aria-describedby={short ? 'admin-q-hint' : undefined} />
          {short && <p id="admin-q-hint" className="muted text-sm">Type at least 2 characters.</p>}
        </div>
        <select className="inp filter-select" aria-label="Status" value={status} onChange={e => setStatus(e.target.value)}>
          {STATUSES.map(s => <option key={s.value} value={s.value}>{s.label}</option>)}
        </select>
      </div>

      {loadError ? <LoadError onRetry={load} what="users" /> : (
        <div className="card table-wrap flush">
          <table className="pocket-table admin-table">
            <thead>
              <tr><th>Name</th><th>Email</th><th>Last seen</th><th className="admin-joined">Joined</th><th>Status</th><th><span className="sr-only">Actions</span></th></tr>
            </thead>
            <tbody>
              {items.map(u => (
                <tr key={u.id} className="entry-row keep-actions">
                  <td data-label="Name" className="cell-title bold">{u.name}</td>
                  <td data-label="Email" className="cell-meta cell-sep cell-last admin-email">{u.email}</td>
                  <td data-label="Last seen" className="cell-meta admin-seen muted text-sm">
                    {u.lastSeenAt
                      ? <time dateTime={u.lastSeenAt} title={new Date(u.lastSeenAt).toLocaleString()}>{fmtAgo(u.lastSeenAt)}</time>
                      : 'never'}
                  </td>
                  <td data-label="Joined" className="cell-d admin-joined muted text-sm">{fmtDate(u.createdAt?.slice(0, 10))}</td>
                  <td data-label="Status" className="cell-amount"><StatusChip u={u} /></td>
                  <td data-label="" className="cell-actions">
                    {u.id !== me?.id && (
                      <span className="row-actions">
                        {u.status === 'blocked'
                          ? <RowAction label={`Unblock ${u.name}`} onClick={() => unblock(u)}>Unblock</RowAction>
                          : u.role !== 'admin' && <RowAction label={`Block ${u.name}`} onClick={() => setBlocking(u)}>Block</RowAction>}
                        {u.status !== 'blocked' && (
                          <RowAction label={`Message ${u.name}`} onClick={() => setSending(u)}>Message</RowAction>
                        )}
                        <RowAction label={`Reset password for ${u.name}`} onClick={() => makeResetLink(u)}>Reset password</RowAction>
                      </span>
                    )}
                  </td>
                </tr>
              ))}
              {loaded && items.length === 0 && (
                <tr><td colSpan={6} className="table-empty">No users match.</td></tr>
              )}
            </tbody>
          </table>
        </div>
      )}
      {hasMore && <LoadMore onClick={loadMore} busy={loadingMore} what="users" />}

      {blocking && <BlockDialog user={blocking} onClose={() => setBlocking(null)} onBlocked={onBlocked} />}
      {reset && (
        <ResetDialog user={reset.user} result={reset.result} onClose={() => setReset(null)}
          onMade={() => replace({ ...reset.user, resetPending: true })} />
      )}
      {sending && (
        <SendDialog user={sending} onClose={() => setSending(null)}
          onSent={() => { toast.success(`Sent to ${sending.name}`); setSending(null) }} />
      )}
    </div>
  )
}
