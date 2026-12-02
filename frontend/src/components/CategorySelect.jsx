import { useState } from 'react'
import api from '../api/client'
import { errMsg } from '../lib/format'

const NEW = '__new__'

// A category <select> whose last option, "+ New category…", turns into an
// inline input so a category can be created without leaving the form.
// kind: 'expense' | 'income' | 'debt'. onCreated(cat) lets the caller add the
// new category to its list; the new category is also selected.
export default function CategorySelect({ id, kind, cats, value, onChange, onCreated, required, autoFocus }) {
  const [adding, setAdding] = useState(false)
  const [name, setName] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const create = async () => {
    const trimmed = name.trim()
    if (!trimmed || busy) return
    setBusy(true); setError('')
    try {
      const { data } = await api.post('/settings/categories', { name: trimmed, kind })
      onCreated?.({ id: data.id, name: data.name })
      onChange(data.name)
      setAdding(false); setName('')
    } catch (err) {
      setError(errMsg(err, 'Could not add category'))
    } finally { setBusy(false) }
  }

  if (adding) {
    return (
      <div>
        <div className="row-8">
          <input id={id} className="inp" autoFocus placeholder="New category name" value={name} maxLength={40}
            aria-label="New category name"
            onChange={e => setName(e.target.value)}
            onKeyDown={e => {
              if (e.key === 'Enter') { e.preventDefault(); create() }
              if (e.key === 'Escape') { e.stopPropagation(); setAdding(false) }
            }} />
          <button type="button" className="btn-violet" style={{ flexShrink: 0, padding: '8px 16px' }} disabled={busy || !name.trim()} onClick={create}>
            {busy ? 'Adding…' : 'Add'}
          </button>
          <button type="button" className="btn-ghost" style={{ flexShrink: 0, padding: '8px 14px' }} onClick={() => { setAdding(false); setError('') }}>Cancel</button>
        </div>
        {error && <div className="field-error" role="alert">{error}</div>}
      </div>
    )
  }

  return (
    <select id={id} className="inp" value={value} required={required} autoFocus={autoFocus}
      onChange={e => {
        if (e.target.value === NEW) { setAdding(true); return }
        onChange(e.target.value)
      }}>
      <option value="">{cats.length ? 'Select category…' : 'No categories yet'}</option>
      {cats.map(c => <option key={c.id} value={c.name}>{c.name}</option>)}
      <option value={NEW}>+ New category…</option>
    </select>
  )
}
