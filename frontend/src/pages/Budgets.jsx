import { useEffect, useState } from 'react'
import api from '../api/client'
import LoadError from '../components/LoadError'
import Modal from '../components/Modal'
import { useToast } from '../components/Toast'
import { useConfirm } from '../components/ConfirmDialog'
import { useSettings } from '../contexts/SettingsContext'
import { thisMonthISO } from '../lib/dates'
import { fmtMonth, errMsg } from '../lib/format'
import { colorAt, DANGER } from '../lib/colors'
import RowActions from '../components/RowActions'


export default function Budgets() {
  const [budgets, setBudgets] = useState([])
  const [cats, setCats] = useState([])
  const [month, setMonth] = useState(thisMonthISO)
  const [loadError, setLoadError] = useState(false)
  const [modal, setModal] = useState(false)
  const [editingId, setEditingId] = useState(null)
  const [form, setForm] = useState({ category: '', limit: '' })
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const [importing, setImporting] = useState(false)
  const toast = useToast()
  const confirm = useConfirm()
  const { money, settings } = useSettings()

  const openAdd = () => { setEditingId(null); setForm({ category: '', limit: '' }); setError(''); setModal(true) }
  const openEdit = b => { setEditingId(b.id); setForm({ category: b.category, limit: String(b.limit) }); setError(''); setModal(true) }
  const closeModal = () => { setModal(false); setEditingId(null) }

  const load = () => api.get(`/budgets?month=${month}`)
    .then(r => { setBudgets(r.data); setLoadError(false) })
    .catch(() => setLoadError(true))
  useEffect(() => { load() }, [month]) // eslint-disable-line react-hooks/exhaustive-deps -- load only reads month
  useEffect(() => {
    api.get('/expense-categories').then(r => setCats(r.data || [])).catch(() => {})
  }, [])

  const submit = async e => {
    e.preventDefault()
    if (saving) return
    setError(''); setSaving(true)
    try {
      const payload = { category: form.category, month, limit: Number(form.limit) }
      if (editingId) await api.patch(`/budgets/${editingId}`, payload)
      else await api.post('/budgets', payload)
      toast.success(editingId ? 'Budget updated' : `Budget set: ${money(payload.limit)} for ${form.category}`)
      closeModal(); setForm({ category: '', limit: '' }); load()
    } catch (err) {
      setError(errMsg(err, 'Could not save budget'))
    } finally { setSaving(false) }
  }

  const importPrevious = async () => {
    if (importing) return
    setImporting(true)
    try {
      const { data } = await api.post('/budgets/import', { month })
      const from = fmtMonth(data.fromMonth)
      toast.success(
        data.imported === 0
          ? `Nothing to import from ${from}`
          : `Imported ${data.imported} budget${data.imported === 1 ? '' : 's'} from ${from}` +
            (data.skipped ? ` (${data.skipped} already set)` : '')
      )
      load()
    } catch (err) {
      toast.error(errMsg(err, 'Could not import budgets'))
    } finally { setImporting(false) }
  }

  const del = async b => {
    const ok = await confirm({ title: `Delete the ${b.category} budget?`, message: `${money(b.limit)} cap for ${fmtMonth(b.month)}`, confirmLabel: 'Delete', danger: true })
    if (!ok) return
    try {
      await api.delete(`/budgets/${b.id}`)
      load()
      toast.success('Budget deleted', {
        action: {
          label: 'Undo',
          onClick: async () => {
            try { await api.post('/budgets', { category: b.category, month: b.month, limit: b.limit }); load() }
            catch (err) { toast.error(errMsg(err, 'Could not restore the budget')) }
          },
        },
      })
    } catch (err) {
      toast.error(errMsg(err, 'Could not delete the budget'))
    }
  }

  const overCount = budgets.filter(b => b.overLimit).length

  return (
    <>
      <div className="page-topbar">
        <div className="page-title">
          <h1 className="page-h1">Budgets</h1>
          <p className="page-sub">
            {fmtMonth(month)}{overCount > 0 ? ` · ${overCount} over limit` : ''}
          </p>
        </div>
        <div className="topbar-controls">
          <input type="month" aria-label="Month" value={month} onChange={e => e.target.value && setMonth(e.target.value)}
            className="inp filter-select" />
          <button className="btn-ghost" onClick={importPrevious} disabled={importing}
            style={{ minHeight: 40, padding: '8px 20px', fontSize: 14, flexShrink: 0 }}>
            {importing ? 'Importing…' : 'Import last month'}
          </button>
        </div>
        <button className="btn-violet page-add" onClick={openAdd}>+ Add budget</button>
      </div>

      {loadError ? <LoadError what="your budgets" onRetry={load} /> : budgets.length === 0 ? (
        <p className="muted">No budgets for this month. Add one to start nudging yourself.</p>
      ) : (
        <div className="entity-grid">
          {budgets.map((b, i) => {
            const pct = b.limit > 0 ? Math.min((b.spent / b.limit) * 100, 100) : 0
            const color = b.overLimit ? DANGER : colorAt(i)
            return (
              <div key={b.id} className="card" style={{ border: b.overLimit ? '1px solid #ffd9cf' : '1px solid #f0e5d7' }}>
                <div className="entity-card-head">
                  <div className="title-block" style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                    <span style={{ fontWeight: 700, fontFamily: '"Bricolage Grotesque"', fontSize: 16 }}>{b.category}</span>
                    {b.overLimit && <span className="pill pill-danger">Over limit</span>}
                  </div>
                  <RowActions variant="card" name={`${b.category} budget`} onEdit={() => openEdit(b)} onDelete={() => del(b)} />
                </div>
                <div style={{ height: 8, background: '#f0e5d7', borderRadius: 999, overflow: 'hidden', marginBottom: 10 }}>
                  <div style={{ height: 8, background: color, borderRadius: 999, width: `${pct}%`, transition: 'width 0.3s' }} />
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 13, color: '#6f6880' }}>
                  <span>{money(b.spent)} spent</span>
                  <span className="strong-ink">{money(b.limit)} cap</span>
                </div>
                <div style={{ marginTop: 6, fontSize: 13, color: b.overLimit ? '#9c3a22' : '#0b6b52', fontWeight: 700 }}>
                  {b.overLimit ? `${money(Math.abs(b.remaining))} over` : `${money(b.remaining)} left`}
                </div>
              </div>
            )
          })}
        </div>
      )}

      {modal && (
        <Modal title={editingId ? 'Edit budget cap' : 'Set a budget cap'} onClose={closeModal}>
          <form onSubmit={submit} className="stack">
            <div>
              <label className="lbl" htmlFor="bud-category">Category</label>
              {cats.length === 0 ? (
                <input id="bud-category" className="inp" type="text" placeholder="e.g. Groceries" required value={form.category} onChange={e => setForm(f => ({ ...f, category: e.target.value }))} />
              ) : (
                <select id="bud-category" className="inp" required value={form.category} onChange={e => setForm(f => ({ ...f, category: e.target.value }))}>
                  <option value="">Select category…</option>
                  {cats.map(c => <option key={c.id} value={c.name}>{c.name}</option>)}
                </select>
              )}
            </div>
            <div>
              <label className="lbl" htmlFor="bud-limit">Monthly cap ({settings.currencySymbol})</label>
              <input id="bud-limit" className="inp tnum" type="number" inputMode="numeric" min="0" step="1" placeholder="0" required value={form.limit} onChange={e => setForm(f => ({ ...f, limit: e.target.value }))} />
            </div>
            {error && <div className="form-error" role="alert">{error}</div>}
            <div className="actions-end">
              <button type="button" className="btn-ghost" onClick={closeModal}>Never mind</button>
              <button type="submit" className="btn-violet" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button>
            </div>
          </form>
        </Modal>
      )}
    </>
  )
}
