import { useEffect, useRef, useState } from 'react'
import api from '../api/client'
import { useAuth } from '../contexts/AuthContext'
import { useSettings } from '../contexts/SettingsContext'
import { useToast } from '../components/Toast'
import { useConfirm } from '../components/ConfirmDialog'
import Modal from '../components/Modal'
import { errMsg } from '../lib/format'
import { pushState, enablePush, disablePush } from '../lib/push'

function CategoryChip({ cat, onRename, onDelete }) {
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState(cat.name)
  const busy = useRef(false)

  const commit = async () => {
    if (busy.current) return
    const trimmed = draft.trim()
    setEditing(false)
    if (!trimmed || trimmed === cat.name) { setDraft(cat.name); return }
    busy.current = true
    try {
      await onRename(cat.id, trimmed)
    } catch {
      setDraft(cat.name)
    } finally {
      busy.current = false
    }
  }

  if (editing) {
    return (
      <input
        autoFocus
        className="inp"
        style={{ width: 140, minHeight: 32, padding: '4px 10px', fontSize: 13 }}
        value={draft}
        onChange={e => setDraft(e.target.value)}
        onBlur={commit}
        onKeyDown={e => {
          if (e.key === 'Enter') { e.preventDefault(); commit() }
          if (e.key === 'Escape') { setDraft(cat.name); setEditing(false) }
        }}
      />
    )
  }

  return (
    <span style={{ display: 'inline-flex', alignItems: 'center', gap: 4, background: '#f0e5d7', borderRadius: 999, padding: '5px 8px 5px 14px', fontSize: 13, fontWeight: 700 }}>
      <button type="button" onClick={() => { setDraft(cat.name); setEditing(true) }} title="Rename"
        aria-label={`Rename ${cat.name}`} className="chip-name">
        {cat.name}
      </button>
      <button type="button" onClick={() => onDelete(cat)} title="Delete" aria-label={`Delete ${cat.name}`} className="chip-del">×</button>
    </span>
  )
}

function CategoryManager({ title, cats, onAdd, onRename, onDelete }) {
  const [name, setName] = useState('')
  const [saving, setSaving] = useState(false)
  const submit = async e => {
    e.preventDefault()
    if (saving) return
    const trimmed = name.trim()
    if (!trimmed) return
    setSaving(true)
    try {
      await onAdd(trimmed)
      setName('')
    } catch { /* onAdd reported it */ } finally { setSaving(false) }
  }
  return (
    <div className="card stack-tight">
      <div style={{ fontFamily: '"Bricolage Grotesque"', fontWeight: 800, fontSize: 15 }}>{title}</div>
      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, minHeight: 28, alignItems: 'center' }}>
        {cats.length === 0
          ? <span className="muted text-13">No categories yet</span>
          : cats.map(c => (
            <CategoryChip key={c.id} cat={c} onRename={onRename} onDelete={onDelete} />
          ))}
      </div>
      <form onSubmit={submit} className="row-8">
        <input className="inp" style={{ flex: 1 }} placeholder="New category…" maxLength={40} aria-label={`New ${title.toLowerCase()}`} value={name}
          onChange={e => setName(e.target.value)} />
        <button type="submit" className="btn-violet" disabled={saving}
          style={{ flexShrink: 0, minHeight: 40, padding: '8px 16px', fontSize: 14 }}>{saving ? 'Adding…' : 'Add'}</button>
      </form>
    </div>
  )
}

// Shown when a category still has entries: move them to another category of
// the same kind, then delete. (The server refuses to orphan entries.)
function MoveAndDelete({ req, cats, onClose, onDone }) {
  const others = cats.filter(c => c.id !== req.cat.id)
  const [target, setTarget] = useState(others[0]?.id || '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const submit = async e => {
    e.preventDefault()
    if (!target || busy) return
    setBusy(true); setError('')
    try {
      await api.delete(`/settings/categories/${req.cat.id}?moveTo=${target}`)
      onDone(others.find(c => c.id === target))
    } catch (err) { setError(errMsg(err, 'Could not delete the category')) } finally { setBusy(false) }
  }
  return (
    <Modal title={`Delete “${req.cat.name}”?`} onClose={onClose}>
      <form onSubmit={submit} className="stack">
        <p className="muted-15">
          {req.inUse} {req.inUse === 1 ? 'entry uses' : 'entries use'} this category.
          {others.length ? ' Move them to:' : ' Add another category first, so they have somewhere to go.'}
        </p>
        {others.length > 0 && (
          <select className="inp" aria-label="Move entries to" value={target} onChange={e => setTarget(e.target.value)}>
            {others.map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        )}
        {error && <div className="form-error" role="alert">{error}</div>}
        <div className="actions-end">
          <button type="button" className="btn-ghost" onClick={onClose}>Cancel</button>
          <button type="submit" className="btn-danger" disabled={busy || !others.length}>{busy ? 'Moving…' : 'Move and delete'}</button>
        </div>
      </form>
    </Modal>
  )
}

export default function Settings() {
  const { user, logout } = useAuth()
  const { settings: current, loaded, save: saveSettings } = useSettings()
  const [settings, setSettings] = useState(null)
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState('')
  const [cats, setCats] = useState({ expense: [], income: [], debt: [] })
  const [moveReq, setMoveReq] = useState(null)
  const toast = useToast()
  const confirm = useConfirm()

  useEffect(() => { if (loaded && !settings) setSettings(current) }, [loaded]) // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    api.get('/expense-categories').then(r => setCats(c => ({ ...c, expense: r.data || [] }))).catch(() => {})
    api.get('/income/categories').then(r => setCats(c => ({ ...c, income: r.data || [] }))).catch(() => {})
    api.get('/debt-categories').then(r => setCats(c => ({ ...c, debt: r.data || [] }))).catch(() => {})
  }, [])

  const save = async e => {
    e.preventDefault()
    if (saving) return
    setSaving(true); setFormError('')
    try {
      const { currencySymbol, density, showTrend, autoOpenAddExpense, notifyBudget, notifyIou, pushSystem } = settings
      setSettings(await saveSettings({
        currencySymbol: currencySymbol.trim(), density, showTrend, autoOpenAddExpense,
        notifyBudget: notifyBudget !== false, notifyIou: notifyIou !== false, pushSystem: pushSystem === true,
      }))
      toast.success('Settings saved')
    } catch (err) { setFormError(errMsg(err, 'Could not save settings')) } finally { setSaving(false) }
  }

  const addCat = async (kind, name) => {
    try {
      const r = await api.post('/settings/categories', { name, kind })
      setCats(c => ({ ...c, [kind]: [...c[kind], r.data] }))
    } catch (err) { toast.error(errMsg(err, 'Could not add category')); throw err }
  }

  const renameCat = async (kind, id, name) => {
    try {
      const r = await api.patch(`/settings/categories/${id}`, { name })
      setCats(c => ({ ...c, [kind]: c[kind].map(x => x.id === id ? { ...x, name: r.data.name } : x) }))
      toast.success(`Renamed to ${r.data.name}; existing entries follow`)
    } catch (err) { toast.error(errMsg(err, 'Could not rename category')); throw err }
  }

  const removeCat = (kind, id) => setCats(c => ({ ...c, [kind]: c[kind].filter(x => x.id !== id) }))

  const delCat = async (kind, cat) => {
    if (!await confirm({ title: `Delete “${cat.name}”?`, confirmLabel: 'Delete', danger: true })) return
    try {
      await api.delete(`/settings/categories/${cat.id}`)
      removeCat(kind, cat.id)
      toast.success(`Deleted ${cat.name}`)
    } catch (err) {
      const body = err?.response?.data?.error
      if (err?.response?.status === 409 && body?.code === 'category_in_use') {
        setMoveReq({ kind, cat, inUse: body.inUse })
      } else {
        toast.error(errMsg(err, 'Could not delete category'))
      }
    }
  }

  if (!settings) return <p className="muted">Loading…</p>

  return (
    <>
      <div>
        <h1 className="page-h1">Settings</h1>
        <p className="page-sub">Preferences and categories</p>
      </div>

      <form onSubmit={save} style={{ maxWidth: 480 }}>
        <div className="card" style={{ display: 'flex', flexDirection: 'column', gap: 20 }}>
          <div>
            <label className="lbl" htmlFor="currency">Currency symbol</label>
            <input className="inp" id="currency" type="text" maxLength={4} required value={settings.currencySymbol}
              onChange={e => setSettings(s => ({ ...s, currencySymbol: e.target.value }))} />
          </div>
          <div>
            <label className="lbl" htmlFor="density">Display density</label>
            <select className="inp" id="density" value={settings.density}
              onChange={e => setSettings(s => ({ ...s, density: e.target.value }))}>
              <option>Comfortable</option>
              <option>Compact</option>
            </select>
          </div>
          <div className="row-center-12">
            <input type="checkbox" id="showTrend" checked={settings.showTrend}
              onChange={e => setSettings(s => ({ ...s, showTrend: e.target.checked }))}
              className="checkbox" />
            <label htmlFor="showTrend" className="check-label">Show trend chart on dashboard</label>
          </div>
          <div className="row-center-12">
            <input type="checkbox" id="autoOpenAddExpense" checked={settings.autoOpenAddExpense !== false}
              onChange={e => setSettings(s => ({ ...s, autoOpenAddExpense: e.target.checked }))}
              className="checkbox" />
            <label htmlFor="autoOpenAddExpense" className="check-label">Open “Log an expense” when the app opens</label>
          </div>
          <fieldset className="settings-group">
            <legend className="lbl">Notifications</legend>
            <div className="row-center-12">
              <input type="checkbox" id="notifyBudget" checked={settings.notifyBudget !== false}
                onChange={e => setSettings(s => ({ ...s, notifyBudget: e.target.checked }))}
                className="checkbox" />
              <label htmlFor="notifyBudget" className="check-label">When a budget is almost used or over</label>
            </div>
            <div className="row-center-12">
              <input type="checkbox" id="notifyIou" checked={settings.notifyIou !== false}
                onChange={e => setSettings(s => ({ ...s, notifyIou: e.target.checked }))}
                className="checkbox" />
              <label htmlFor="notifyIou" className="check-label">When an IOU is due tomorrow or overdue</label>
            </div>
            <PushToggle pushSystem={settings.pushSystem === true}
              onPushSystem={v => setSettings(s => ({ ...s, pushSystem: v }))} />
          </fieldset>
          {formError && <div className="form-error" role="alert">{formError}</div>}
          <button type="submit" className="btn-violet" disabled={saving} style={{ alignSelf: 'flex-start' }}>
            {saving ? 'Saving…' : 'Save settings'}
          </button>
        </div>
      </form>

      <div style={{ maxWidth: 480, display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div style={{ fontSize: 11, fontWeight: 700, letterSpacing: '0.1em', textTransform: 'uppercase', color: '#6f6880', marginTop: 8 }}>Categories</div>
        <CategoryManager title="Expense categories" cats={cats.expense}
          onAdd={name => addCat('expense', name)} onRename={(id, name) => renameCat('expense', id, name)} onDelete={cat => delCat('expense', cat)} />
        <CategoryManager title="Income sources" cats={cats.income}
          onAdd={name => addCat('income', name)} onRename={(id, name) => renameCat('income', id, name)} onDelete={cat => delCat('income', cat)} />
        <CategoryManager title="Debt categories" cats={cats.debt}
          onAdd={name => addCat('debt', name)} onRename={(id, name) => renameCat('debt', id, name)} onDelete={cat => delCat('debt', cat)} />
      </div>

      {moveReq && (
        <MoveAndDelete req={moveReq} cats={cats[moveReq.kind]} onClose={() => setMoveReq(null)}
          onDone={to => {
            removeCat(moveReq.kind, moveReq.cat.id)
            toast.success(`Moved entries to ${to.name} and deleted ${moveReq.cat.name}`)
            setMoveReq(null)
          }} />
      )}

      <div style={{ maxWidth: 480, borderTop: '1px solid #f0e5d7', paddingTop: 20, marginTop: 8 }}>
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
          <div>
            <div style={{ fontWeight: 700, fontSize: 15 }}>{user?.name}</div>
            <div className="sub-meta">{user?.email}</div>
          </div>
          <button onClick={logout} className="btn-signout" style={{ flexShrink: 0 }}>
            Sign out
          </button>
        </div>
      </div>
    </>
  )
}

const PUSH_NOTE = {
  unsupported: 'This browser can’t show notifications.',
  'ios-install': 'On iPhone and iPad, add Pocket to your Home Screen first (Share, then Add to Home Screen), and turn this on in the installed app.',
  denied: 'Notifications are blocked for Pocket in this browser’s settings. Allow them there, then come back.',
}

// PushToggle turns Web Push on or off for this device at once (it is not part
// of Save: each device has its own subscription). Permission is asked only
// when the box is ticked.
function PushToggle({ pushSystem, onPushSystem }) {
  const toast = useToast()
  const [state, setState] = useState('loading')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    let live = true
    pushState().then(s => { if (live) setState(s) }).catch(() => { if (live) setState('disabled') })
    return () => { live = false }
  }, [])

  if (state === 'loading' || state === 'disabled') return null
  const change = async on => {
    setBusy(true)
    try {
      const next = on ? await enablePush() : await disablePush()
      setState(next)
      if (on && next === 'on') toast.success('This device will get notifications')
    } catch {
      toast.error(on ? 'Could not turn on notifications for this device' : 'Could not turn them off')
    } finally {
      setBusy(false)
    }
  }
  const usable = state === 'on' || state === 'off'
  return (
    <>
      <div className="row-center-12">
        <input type="checkbox" id="pushDevice" className="checkbox" checked={state === 'on'} disabled={!usable || busy}
          onChange={e => change(e.target.checked)} aria-describedby={PUSH_NOTE[state] ? 'push-note' : undefined} />
        <label htmlFor="pushDevice" className="check-label">Notify me on this device</label>
      </div>
      {PUSH_NOTE[state] && <p id="push-note" className="muted text-sm push-state">{PUSH_NOTE[state]}</p>}
      {state === 'on' && (
        <div className="row-center-12">
          <input type="checkbox" id="pushSystem" className="checkbox" checked={pushSystem}
            onChange={e => onPushSystem(e.target.checked)} />
          <label htmlFor="pushSystem" className="check-label">Also send budget and IOU alerts to my devices</label>
        </div>
      )}
    </>
  )
}
