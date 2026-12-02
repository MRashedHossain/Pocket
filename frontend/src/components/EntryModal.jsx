import { useEffect, useState } from 'react'
import api from '../api/client'
import DateField from './DateField'
import Modal from './Modal'
import CategorySelect from './CategorySelect'
import { useToast } from './Toast'
import { useSettings } from '../contexts/SettingsContext'
import { todayISO } from '../lib/dates'
import { errMsg } from '../lib/format'
import { ENTRY_KINDS, METHODS, entryPayload } from '../lib/entryKinds'

const readLast = key => {
  if (!key) return {}
  try { return JSON.parse(localStorage.getItem(key)) || {} } catch { return {} }
}

function formFor(cfg, entry) {
  if (entry) {
    const f = { date: entry.date, category: entry.category, amount: String(entry.amount), note: entry.note || '' }
    if (cfg.hasMethod) f.method = entry.method || 'Cash'
    return f
  }
  const f = { date: todayISO(), category: '', amount: '', note: '' }
  if (cfg.hasMethod) f.method = 'Cash'
  return { ...f, ...readLast(cfg.rememberKey) }
}

// EntryModal adds a new income or expense entry (entry = null) or edits one.
// kind is 'expense' or 'income'. Pass `cats` when the caller already has the
// category list; otherwise the modal fetches it. onCategoryCreated(cat) runs
// when the user adds a category inline.
// onDelete(entry), when given, adds a Delete button to the edit form: on a
// phone, tapping a row opens this form and Delete lives here.
export default function EntryModal({ kind = 'expense', entry = null, cats: catsProp, onClose, onSaved, onCategoryCreated, onDelete }) {
  const cfg = ENTRY_KINDS[kind]
  const id = name => `${cfg.idPrefix}-${name}`
  const [form, setForm] = useState(() => formFor(cfg, entry))
  const [fetchedCats, setFetchedCats] = useState([])
  const [addedCats, setAddedCats] = useState([])
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const toast = useToast()
  const { money } = useSettings()
  const baseCats = catsProp ?? fetchedCats
  const cats = [...baseCats, ...addedCats.filter(a => !baseCats.some(c => c.id === a.id))]
  const set = field => v => setForm(f => ({ ...f, [field]: v }))

  useEffect(() => {
    if (catsProp) return
    api.get(cfg.catsPath).then(r => setFetchedCats(r.data || [])).catch(() => {})
  }, [catsProp, cfg.catsPath])

  // A remembered category that has since been deleted shouldn't stay selected.
  const catsKnown = baseCats.length > 0
  useEffect(() => {
    if (!entry && catsKnown && form.category && !cats.some(c => c.name === form.category)) {
      setForm(f => ({ ...f, category: '' }))
    }
  }, [catsKnown]) // eslint-disable-line react-hooks/exhaustive-deps

  const submit = async e => {
    e.preventDefault()
    if (saving) return
    if (!form.category) { setError(cfg.pickCat); return }
    setError(''); setSaving(true)
    try {
      const payload = entryPayload(cfg, form)
      if (entry) {
        await api.patch(`${cfg.path}/${entry.id}`, payload)
        toast.success(cfg.updated)
      } else {
        await api.post(cfg.path, payload)
        if (cfg.rememberKey) {
          try { localStorage.setItem(cfg.rememberKey, JSON.stringify({ category: form.category, method: form.method })) } catch { /* private mode */ }
        }
        toast.success(`Logged ${money(payload.amount)} · ${form.category}`)
      }
      onSaved?.()
    } catch (err) {
      setError(errMsg(err, 'Failed to save'))
    } finally {
      setSaving(false)
    }
  }

  const dateField = (
    <div>
      <label className="lbl" htmlFor={id('date')}>Date</label>
      <DateField id={id('date')} label="Date" required value={form.date} onChange={set('date')} />
    </div>
  )

  return (
    <Modal title={entry ? cfg.titleEdit : cfg.titleNew} onClose={onClose}>
      <form onSubmit={submit} className="stack">
        <div className="form-row">
          <div>
            <label className="lbl" htmlFor={id('amount')}>Amount</label>
            <input id={id('amount')} className="inp tnum" type="number" inputMode="numeric" min="1" step="1" required
              placeholder="0" autoFocus={!entry} value={form.amount}
              onChange={e => set('amount')(e.target.value)} />
          </div>
          <div>
            <label className="lbl" htmlFor={id('category')}>{cfg.catLabel}</label>
            <CategorySelect id={id('category')} kind={cfg.kind} cats={cats} value={form.category}
              onChange={set('category')}
              onCreated={c => { setAddedCats(a => [...a, c]); onCategoryCreated?.(c) }} />
          </div>
        </div>
        {cfg.hasMethod ? (
          <div className="form-row">
            {dateField}
            <div>
              <label className="lbl" htmlFor={id('method')}>Method</label>
              <select id={id('method')} className="inp" value={form.method} onChange={e => set('method')(e.target.value)}>
                {METHODS.map(m => <option key={m}>{m}</option>)}
              </select>
            </div>
          </div>
        ) : dateField}
        <div>
          <label className="lbl" htmlFor={id('note')}>Note</label>
          <input id={id('note')} className="inp" type="text" maxLength={200} placeholder={cfg.notePlaceholder}
            value={form.note} onChange={e => set('note')(e.target.value)} />
        </div>
        {error && <div className="form-error" role="alert">{error}</div>}
        <div className="modal-actions">
          {entry && onDelete && (
            <button type="button" className="btn-ghost btn-ghost-danger" onClick={() => onDelete(entry)}>Delete</button>
          )}
          <button type="button" className="btn-ghost" onClick={onClose}>Never mind</button>
          <button type="submit" className="btn-violet" disabled={saving}>{saving ? 'Saving…' : entry ? 'Save changes' : 'Log it'}</button>
        </div>
      </form>
    </Modal>
  )
}
