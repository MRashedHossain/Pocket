import { useEffect, useState } from 'react'
import api from '../../api/client'
import { usePagedList } from '../../lib/usePagedList'
import { fmtAgo } from '../../lib/format'
import LoadMore from '../../components/LoadMore'
import LoadError from '../../components/LoadError'
import { AdminHeader } from './shared'

const ACTIONS = [
  { value: '', label: 'All actions' },
  { value: 'block', label: 'Blocked' },
  { value: 'unblock', label: 'Unblocked' },
  { value: 'reset_password', label: 'Reset link' },
  { value: 'notify', label: 'Message' },
  { value: 'announce', label: 'Announcement' },
  { value: 'grant_admin', label: 'Made admin' },
]
const ACTION_LABEL = Object.fromEntries(ACTIONS.map(a => [a.value, a.label]))

export function auditPath(adminId, action) {
  const p = new URLSearchParams()
  if (adminId) p.set('adminId', adminId)
  if (action) p.set('action', action)
  const q = p.toString()
  return q ? `/admin/audit?${q}` : '/admin/audit'
}

// What happened, in a few words, from the row's detail.
export function auditSummary(row) {
  const d = row.detail || {}
  switch (row.action) {
    case 'block': return d.reason ? `Reason: ${d.reason}` : ''
    case 'notify': return d.title ? `“${d.title}”` : ''
    case 'announce': return d.title ? `“${d.title}” to ${d.users ?? '?'} users` : ''
    case 'reset_password': return d.delivery === 'email' ? 'Emailed' : 'Link copied'
    case 'grant_admin': return d.source === 'ADMIN_EMAILS' ? 'From ADMIN_EMAILS' : ''
    default: return ''
  }
}

export default function AdminAudit() {
  const [admins, setAdmins] = useState([])
  const [adminId, setAdminId] = useState('')
  const [action, setAction] = useState('')
  const { items, load, loadMore, hasMore, loadingMore, loadError } = usePagedList(auditPath(adminId, action))
  const [loaded, setLoaded] = useState(false)

  useEffect(() => { api.get('/admin/admins').then(r => setAdmins(r.data)).catch(() => {}) }, [])
  useEffect(() => { load().finally(() => setLoaded(true)) }, [load])

  return (
    <div className="stack">
      <AdminHeader sub="Every admin action, newest first." />
      <div className="admin-toolbar">
        <select className="inp filter-select" aria-label="By admin" value={adminId} onChange={e => setAdminId(e.target.value)}>
          <option value="">All admins</option>
          {admins.map(a => <option key={a.id} value={a.id}>{a.name}</option>)}
        </select>
        <select className="inp filter-select" aria-label="Action" value={action} onChange={e => setAction(e.target.value)}>
          {ACTIONS.map(a => <option key={a.value} value={a.value}>{a.label}</option>)}
        </select>
      </div>
      {loadError ? <LoadError onRetry={load} what="the audit log" /> : (
        <div className="card table-wrap flush">
          <table className="pocket-table admin-table">
            <thead>
              <tr><th>Action</th><th>When</th><th>By</th><th>Account</th><th>Details</th></tr>
            </thead>
            <tbody>
              {items.map(r => (
                <tr key={r.id} className="entry-row keep-actions audit-row">
                  <td data-label="Action" className="cell-title bold">{ACTION_LABEL[r.action] || r.action}</td>
                  <td data-label="When" className="cell-amount admin-seen muted text-sm">
                    <time dateTime={r.createdAt} title={new Date(r.createdAt).toLocaleString()}>{fmtAgo(r.createdAt)}</time>
                  </td>
                  <td data-label="By" className="cell-meta">{r.adminName || 'System'}</td>
                  <td data-label="Account" className="cell-meta cell-sep admin-email">
                    {r.targetName ? <span title={r.targetEmail || undefined}>{r.targetName}</span> : r.action === 'announce' ? 'Everyone active' : '—'}
                  </td>
                  <td data-label="Details" className="cell-meta cell-sep cell-last muted text-sm">{auditSummary(r) || null}</td>
                </tr>
              ))}
              {loaded && items.length === 0 && (
                <tr><td colSpan={5} className="table-empty">Nothing recorded yet.</td></tr>
              )}
            </tbody>
          </table>
        </div>
      )}
      {hasMore && <LoadMore onClick={loadMore} busy={loadingMore} what="entries" />}
    </div>
  )
}
