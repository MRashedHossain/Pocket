import { useEffect, useState } from 'react'
import api from '../../api/client'
import { usePagedList } from '../../lib/usePagedList'
import { fmtAgo } from '../../lib/format'
import { useToast } from '../../components/Toast'
import { useConfirm } from '../../components/ConfirmDialog'
import LoadMore from '../../components/LoadMore'
import LoadError from '../../components/LoadError'
import { AdminHeader, MessageFields, messageReady } from './shared'

// While an announcement is being sent, the list refreshes this often.
export const PROGRESS_POLL_MS = 2000

const STATUS = {
  queued: { label: 'Queued', className: 'pill pill-mute' },
  sending: { label: 'Sending', className: 'pill pill-amber' },
  done: { label: 'Sent', className: 'pill pill-ok' },
  failed: { label: 'Failed', className: 'pill pill-danger' },
}

export const isRunning = a => a.status === 'queued' || a.status === 'sending'

function Progress({ a }) {
  const pct = a.total > 0 ? Math.min(100, Math.round((a.sent / a.total) * 100)) : 100
  return (
    <div className="announce-progress">
      <div className="announce-bar" role="progressbar" aria-label={`${a.title} progress`}
        aria-valuemin={0} aria-valuemax={a.total} aria-valuenow={a.sent}>
        <span style={{ width: `${pct}%` }} />
      </div>
      <span className="muted text-sm">{a.sent} of {a.total} users</span>
    </div>
  )
}

export default function AdminAnnouncements() {
  const toast = useToast()
  const confirm = useConfirm()
  const [msg, setMsg] = useState({ title: '', body: '', link: '' })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [stats, setStats] = useState(null)
  const { items, setItems, load, loadMore, hasMore, loadingMore, loadError } = usePagedList('/admin/announcements')
  const [loaded, setLoaded] = useState(false)

  useEffect(() => { load().finally(() => setLoaded(true)) }, [load])
  useEffect(() => { api.get('/admin/stats').then(r => setStats(r.data)).catch(() => {}) }, [])

  const running = items.some(isRunning)
  useEffect(() => {
    if (!running) return undefined
    const id = setInterval(load, PROGRESS_POLL_MS)
    return () => clearInterval(id)
  }, [running, load])

  const submit = async e => {
    e.preventDefault()
    if (busy || !messageReady(msg)) return
    const who = stats ? `${stats.activeUsers} active users` : 'every active user'
    if (!await confirm({ title: 'Send to everyone?', message: `“${msg.title.trim()}” goes to ${who}. This can’t be undone.`, confirmLabel: 'Send' })) return
    setBusy(true)
    setError('')
    try {
      const r = await api.post('/admin/announcements', { title: msg.title.trim(), body: msg.body.trim(), link: msg.link })
      setItems(xs => [r.data, ...xs])
      setMsg({ title: '', body: '', link: '' })
      toast.success('Announcement queued')
    } catch (err) {
      setError(err.response?.data?.error?.message || 'Could not send the announcement')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="stack">
      <AdminHeader sub="One message to everyone who used Pocket recently." />
      <section className="card stack-tight announce-form">
        <h2 className="card-h">New announcement</h2>
        <form onSubmit={submit} className="stack">
          <MessageFields msg={msg} setMsg={setMsg} idPrefix="announce" />
          {error && <div className="form-error" role="alert">{error}</div>}
          <div className="actions-end">
            <button type="submit" className="btn-violet" disabled={busy || running || !messageReady(msg)}>
              {busy ? 'Sending…' : running ? 'Wait for the current one' : 'Send to everyone'}
            </button>
          </div>
        </form>
      </section>

      <div className="section-label">Sent</div>
      {loadError ? <LoadError onRetry={load} what="announcements" /> : (
        <ul className="announce-list">
          {items.map(a => (
            <li key={a.id} className="card announce-item">
              <div className="announce-head">
                <strong>{a.title}</strong>
                <span className={(STATUS[a.status] || STATUS.queued).className}>{(STATUS[a.status] || STATUS.queued).label}</span>
              </div>
              <p className="announce-body">{a.body}</p>
              <Progress a={a} />
              <p className="muted text-sm">
                {a.adminName || 'An admin'} · <time dateTime={a.createdAt} title={new Date(a.createdAt).toLocaleString()}>{fmtAgo(a.createdAt)}</time>
              </p>
            </li>
          ))}
          {loaded && items.length === 0 && <li className="muted">No announcements yet.</li>}
        </ul>
      )}
      {hasMore && <LoadMore onClick={loadMore} busy={loadingMore} what="announcements" />}
    </div>
  )
}
