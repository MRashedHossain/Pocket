import { NavLink } from 'react-router-dom'

// Pages a message may link to: a fixed list, never free text, so an admin
// can't send users off-site (the server checks too).
export const LINK_OPTIONS = [
  { value: '', label: 'No link' },
  { value: '/dashboard', label: 'Home' },
  { value: '/expenses', label: 'Expenses' },
  { value: '/income', label: 'Income' },
  { value: '/budgets', label: 'Budgets' },
  { value: '/accounts', label: 'Accounts' },
  { value: '/debts', label: 'IOUs' },
  { value: '/projects', label: 'Projects' },
  { value: '/settings', label: 'Settings' },
]

export const TITLE_MAX = 120
export const BODY_MAX = 1000

// The tabs across the top of every admin page.
export function AdminNav() {
  const tabs = [
    { to: '/admin', label: 'Users', end: true },
    { to: '/admin/audit', label: 'Audit log' },
    { to: '/admin/announcements', label: 'Announcements' },
  ]
  return (
    <nav className="admin-tabs" aria-label="Admin">
      {tabs.map(t => (
        <NavLink key={t.to} to={t.to} end={t.end} className={({ isActive }) => `admin-tab${isActive ? ' active' : ''}`}>
          {t.label}
        </NavLink>
      ))}
    </nav>
  )
}

export function AdminHeader({ sub }) {
  return (
    <>
      <div className="page-topbar">
        <div className="page-title">
          <h1 className="page-h1">Admin</h1>
          <p className="page-sub">{sub}</p>
        </div>
      </div>
      <AdminNav />
    </>
  )
}

// MessageFields: title, message and link, with a preview of the bell item
// the user will see. `msg` is { title, body, link }.
export function MessageFields({ msg, setMsg, idPrefix }) {
  const set = k => e => setMsg(m => ({ ...m, [k]: e.target.value }))
  return (
    <>
      <div>
        <label className="lbl" htmlFor={`${idPrefix}-title`}>Title</label>
        <input id={`${idPrefix}-title`} className="inp" maxLength={TITLE_MAX} required value={msg.title} onChange={set('title')}
          placeholder="Scheduled maintenance" />
      </div>
      <div>
        <label className="lbl" htmlFor={`${idPrefix}-body`}>Message</label>
        <textarea id={`${idPrefix}-body`} className="inp" rows={3} maxLength={BODY_MAX} required value={msg.body} onChange={set('body')}
          placeholder="Pocket will be offline for 10 minutes tonight." />
        <p className="muted text-sm field-count" aria-live="polite">{msg.body.length} / {BODY_MAX}</p>
      </div>
      <div>
        <label className="lbl" htmlFor={`${idPrefix}-link`}>Opens</label>
        <select id={`${idPrefix}-link`} className="inp" value={msg.link} onChange={set('link')}>
          {LINK_OPTIONS.map(o => <option key={o.value} value={o.value}>{o.label}</option>)}
        </select>
      </div>
      <div>
        <div className="section-label" id={`${idPrefix}-preview`}>Preview</div>
        <div className="notif-item unread from-admin notif-preview" aria-labelledby={`${idPrefix}-preview`} role="group">
          <div className="notif-main">
            <span className="notif-icon" aria-hidden="true">✉</span>
            <span className="notif-text">
              <span className="notif-from">From Pocket</span>
              <span className="notif-title">{msg.title.trim() || 'Title'}</span>
              <span className="notif-body">{msg.body.trim() || 'Your message'}</span>
              <span className="notif-time">just now{msg.link ? ` · opens ${LINK_OPTIONS.find(o => o.value === msg.link)?.label}` : ''}</span>
            </span>
          </div>
        </div>
      </div>
    </>
  )
}

export const messageReady = m => m.title.trim() !== '' && m.body.trim() !== ''
