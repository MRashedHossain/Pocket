import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import api from '../api/client'
import Modal from './Modal'
import LoadMore from './LoadMore'
import { usePagedList } from '../lib/usePagedList'
import { fmtAgo } from '../lib/format'

const ICONS = {
  budget_over: '⚠',
  budget_near: '◔',
  iou_due: '⏰',
  iou_overdue: '⏰',
  admin: '✉',
}

// NotificationsPanel lists the user's notifications, newest first. Opening
// one marks it read and goes to its link; "Mark all read" clears the badge.
// Notifications are plain text: title and body are never rendered as HTML.
export default function NotificationsPanel({ onClose, onCountChange }) {
  const { items, setItems, load, loadMore, hasMore, loadingMore, loadError } = usePagedList('/notifications')
  const [loaded, setLoaded] = useState(false)
  const navigate = useNavigate()

  useEffect(() => { load().finally(() => setLoaded(true)) }, [load])

  const unread = items.filter(n => !n.readAt).length

  const markRead = async n => {
    if (n.readAt) return
    setItems(xs => xs.map(x => (x.id === n.id ? { ...x, readAt: new Date().toISOString() } : x)))
    onCountChange?.(c => Math.max(0, c - 1))
    try { await api.post(`/notifications/${n.id}/read`) } catch { /* the next poll corrects the count */ }
  }

  const open = async n => {
    await markRead(n)
    if (n.link) {
      onClose()
      navigate(n.link)
    }
  }

  const markAll = async () => {
    const now = new Date().toISOString()
    setItems(xs => xs.map(x => (x.readAt ? x : { ...x, readAt: now })))
    onCountChange?.(0)
    try { await api.post('/notifications/read-all') } catch { /* the next poll corrects the count */ }
  }

  const dismiss = async n => {
    setItems(xs => xs.filter(x => x.id !== n.id))
    if (!n.readAt) onCountChange?.(c => Math.max(0, c - 1))
    try { await api.delete(`/notifications/${n.id}`) } catch { /* reappears on the next open */ }
  }

  return (
    <Modal id="notifications-panel" title="Notifications" onClose={onClose} className="modal-box notif-panel">
      <div className="notif-head">
        <span className="muted text-13">{unread > 0 ? `${unread} unread` : 'All read'}</span>
        {unread > 0 && <button type="button" className="btn-link" onClick={markAll}>Mark all read</button>}
      </div>
      {loadError ? (
        <p className="muted" role="alert">Couldn’t load notifications. Try again in a moment.</p>
      ) : !loaded ? (
        <p className="muted">Loading…</p>
      ) : items.length === 0 ? (
        <p className="notif-empty">You’re all caught up</p>
      ) : (
        <ul className="notif-list">
          {items.map(n => (
            <li key={n.id} className={`notif-item${n.readAt ? '' : ' unread'}${n.source === 'admin' ? ' from-admin' : ''}`}>
              <button type="button" className="notif-main" onClick={() => open(n)}>
                <span className="notif-icon" aria-hidden="true">{ICONS[n.kind] || '•'}</span>
                <span className="notif-text">
                  {n.source === 'admin' && <span className="notif-from">From Pocket</span>}
                  <span className="notif-title">{!n.readAt && <span className="sr-only">Unread: </span>}{n.title}</span>
                  <span className="notif-body">{n.body}</span>
                  <time className="notif-time" dateTime={n.createdAt} title={new Date(n.createdAt).toLocaleString()}>{fmtAgo(n.createdAt)}</time>
                </span>
              </button>
              <button type="button" className="chip-x notif-dismiss" aria-label={`Dismiss “${n.title}”`} onClick={() => dismiss(n)}>×</button>
            </li>
          ))}
        </ul>
      )}
      {hasMore && <LoadMore onClick={loadMore} busy={loadingMore} what="notifications" />}
    </Modal>
  )
}
