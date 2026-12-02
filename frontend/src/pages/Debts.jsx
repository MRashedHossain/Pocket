import { useEffect, useState } from 'react'
import api from '../api/client'
import DateField from '../components/DateField'
import CategorySelect from '../components/CategorySelect'
import LoadError from '../components/LoadError'
import Modal from '../components/Modal'
import LoadMore from '../components/LoadMore'
import { usePagedList } from '../lib/usePagedList'
import { useToast } from '../components/Toast'
import { useConfirm } from '../components/ConfirmDialog'
import { useSettings } from '../contexts/SettingsContext'
import { fmtDate, errMsg } from '../lib/format'
import RowActions, { RowAction } from '../components/RowActions'

function KindChip({ kind }) {
  const lent = kind === 'lent'
  return (
    <span className="kind-chip" style={{ background: lent ? '#eae1ff' : '#ffe3dc', color: lent ? '#54407f' : '#9c3a22', borderRadius: 999, padding: '4px 12px', fontSize: 12.5, fontWeight: 700 }}>
      {lent ? 'Lent out' : 'Borrowed'}
    </span>
  )
}

export default function Debts() {
  const { items: debts, load, loadMore, hasMore, loadingMore, loadError } = usePagedList('/debts')
  const [debtCats, setDebtCats] = useState([])
  const [modal, setModal] = useState(null)
  const [editingId, setEditingId] = useState(null)
  const [payDebt, setPayDebt] = useState(null)
  const [form, setForm] = useState({ kind: 'lent', person: '', amount: '', due: '', note: '', category: '' })
  const [payForm, setPayForm] = useState({ amount: '', note: '' })
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const [paying, setPaying] = useState(false)
  const [payError, setPayError] = useState('')
  const toast = useToast()
  const confirm = useConfirm()
  const { money, settings } = useSettings()

  useEffect(() => { load() }, [load])
  useEffect(() => {
    api.get('/debt-categories').then(r => setDebtCats(r.data || [])).catch(() => {})
  }, [])

  const blankForm = { kind: 'lent', person: '', amount: '', due: '', note: '', category: '' }
  const openAdd = () => { setEditingId(null); setForm(blankForm); setError(''); setModal('add') }
  const openEdit = d => {
    setEditingId(d.id)
    setForm({ kind: d.kind, person: d.person, amount: String(d.amount), due: d.due || '', note: d.note || '', category: d.category || '' })
    setError(''); setModal('add')
  }
  const closeModal = () => { setModal(null); setEditingId(null); setForm(blankForm) }

  const submit = async e => {
    e.preventDefault()
    if (saving) return
    setError(''); setSaving(true)
    try {
      const payload = { ...form, amount: Number(form.amount), due: form.due, category: form.category }
      if (editingId) await api.patch(`/debts/${editingId}`, payload)
      else await api.post('/debts', payload)
      toast.success(editingId ? 'IOU updated' : `IOU added: ${money(payload.amount)} ${form.kind === 'lent' ? 'lent to' : 'borrowed from'} ${form.person.trim()}`)
      closeModal(); load()
    } catch (err) { setError(errMsg(err, 'Failed to save')) } finally { setSaving(false) }
  }

  const submitPayment = async e => {
    e.preventDefault()
    if (paying) return
    setPaying(true); setPayError('')
    try {
      const amount = Number(payForm.amount)
      await api.post(`/debts/${payDebt.id}/payments`, { amount, note: payForm.note })
      toast.success(amount === payDebt.remaining ? `${payDebt.person}'s IOU is settled` : `Recorded ${money(amount)} from ${payDebt.person}`)
      closePay(); load()
    } catch (err) { setPayError(errMsg(err, 'Could not record the payment')) } finally { setPaying(false) }
  }

  const closePay = () => { setPayDebt(null); setPayForm({ amount: '', note: '' }); setPayError('') }

  const del = async d => {
    const ok = await confirm({
      title: `Delete the IOU with ${d.person}?`,
      message: d.paidAmount > 0 ? `${money(d.amount)} · its ${money(d.paidAmount)} of payments will be deleted too.` : money(d.amount),
      confirmLabel: 'Delete', danger: true,
    })
    if (!ok) return
    try {
      await api.delete(`/debts/${d.id}`); load()
      toast.success('IOU deleted')
    } catch (err) { toast.error(errMsg(err, 'Could not delete IOU')) }
  }

  const open = debts.filter(d => !d.settled)
  const settled = debts.filter(d => d.settled)

  return (
    <>
      <div className="page-topbar">
        <div className="page-title">
          <h1 className="page-h1">IOUs</h1>
          <p className="page-sub">{open.length} open · {settled.length} settled</p>
        </div>
        <button className="btn-violet page-add" onClick={openAdd}>+ Add IOU</button>
      </div>

      {loadError && <LoadError what="your IOUs" onRetry={load} />}

      {open.length > 0 && (
        <section>
          <div className="section-label">Open</div>
          <div className="card table-wrap flush">
            <table className="pocket-table" style={{ minWidth: 600 }}>
              <thead><tr>
                <th>Person</th><th>Category</th><th>Kind</th><th>Note</th><th className="ta-right">Total</th>
                <th className="ta-right">Paid</th><th className="ta-right">Remaining</th><th>Due</th><th />
              </tr></thead>
              <tbody>
                {open.map(d => (
                  <tr key={d.id} className="entry-row keep-actions">
                    <td data-label="Person" className="cell-title bold">{d.person}</td>
                    <td data-label="Category" className="cell-d muted">{d.category || null}</td>
                    <td data-label="Kind" className="cell-meta"><KindChip kind={d.kind} /></td>
                    <td data-label="Note" className="cell-meta cell-sep cell-last muted text-sm">{d.note || null}</td>
                    <td data-label="Total" className="tnum cell-d">{money(d.amount)}</td>
                    <td data-label="Paid" style={{ color: '#0b6b52', fontWeight: 700 }} className="tnum cell-meta cell-sep m-order-2">{money(d.paidAmount)}</td>
                    <td data-label="Remaining" style={{ color: '#9c3a22', fontWeight: 700 }} className="tnum cell-amount">{money(d.remaining)}</td>
                    <td data-label="Due" className="cell-meta cell-sep m-order-1 muted text-sm">{fmtDate(d.due)}</td>
                    <td data-label="" className="cell-actions">
                      <RowActions name={`IOU with ${d.person}`} onEdit={() => openEdit(d)} onDelete={() => del(d)}>
                        <RowAction label={`Pay ${d.person}`} onClick={() => setPayDebt(d)}>Pay</RowAction>
                      </RowActions>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {settled.length > 0 && (
        <section>
          <div className="section-label">Settled</div>
          <div className="card table-wrap flush">
            <table className="pocket-table" style={{ minWidth: 440 }}>
              <thead><tr><th>Person</th><th>Kind</th><th>Note</th><th className="ta-right">Amount</th><th /></tr></thead>
              <tbody>
                {settled.map(d => (
                  <tr key={d.id} className="entry-row keep-actions settled-row">
                    <td data-label="Person" className="cell-title bold">{d.person}</td>
                    <td data-label="Kind" className="cell-meta"><KindChip kind={d.kind} /></td>
                    <td data-label="Note" className="cell-meta cell-sep cell-last muted text-sm">{d.note || null}</td>
                    <td data-label="Amount" className="tnum cell-amount">{money(d.amount)}</td>
                    <td data-label="" className="cell-actions">
                      <RowActions name={`IOU with ${d.person}`} onEdit={() => openEdit(d)} onDelete={() => del(d)} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {hasMore && <LoadMore busy={loadingMore} onClick={loadMore} what="IOUs" />}

      {!loadError && open.length === 0 && settled.length === 0 && (
        <p className="muted">No IOUs recorded yet.</p>
      )}

      {modal === 'add' && (
        <Modal title={editingId ? 'Edit IOU' : 'Add IOU'} onClose={closeModal}>
          <form onSubmit={submit} className="stack">
            <div className="row-8">
              {['lent', 'borrowed'].map(k => (
                <button key={k} type="button" onClick={() => setForm(f => ({ ...f, kind: k }))}
                  style={{ flex: 1, minHeight: 46, padding: '10px 16px', border: `2px solid ${form.kind === k ? '#7b5cf0' : '#f0e5d7'}`, borderRadius: 14, background: form.kind === k ? '#f4efff' : '#fff', color: form.kind === k ? '#7b5cf0' : '#6f6880', fontFamily: '"Bricolage Grotesque"', fontWeight: 700, fontSize: 14, cursor: 'pointer' }}>
                  {k === 'lent' ? 'I lent it out' : 'I borrowed it'}
                </button>
              ))}
            </div>
            <div>
              <label className="lbl" htmlFor="debt-category">Category</label>
              <CategorySelect id="debt-category" kind="debt" cats={debtCats} value={form.category}
                onChange={v => setForm(f => ({ ...f, category: v }))}
                onCreated={c => setDebtCats(cs => [...cs, c])} />
            </div>
            <div className="form-row">
              <div>
                <label className="lbl" htmlFor="debt-person">Who</label>
                <input id="debt-person" className="inp" type="text" maxLength={80} placeholder="Rashed Karim" required value={form.person} onChange={e => setForm(f => ({ ...f, person: e.target.value }))} />
              </div>
              <div>
                <label className="lbl" htmlFor="debt-amount">Amount ({settings.currencySymbol})</label>
                <input id="debt-amount" className="inp tnum" type="number" inputMode="numeric" min="1" step="1" placeholder="0" required value={form.amount} onChange={e => setForm(f => ({ ...f, amount: e.target.value }))} />
              </div>
            </div>
            <div className="form-row">
              <div>
                <label className="lbl" htmlFor="debt-due">Pay back by</label>
                <DateField id="debt-due" label="Pay back by" value={form.due} onChange={v => setForm(f => ({ ...f, due: v }))} />
              </div>
              <div>
                <label className="lbl" htmlFor="debt-note">What for</label>
                <input id="debt-note" className="inp" type="text" maxLength={200} placeholder="Covered his lunch tab" value={form.note} onChange={e => setForm(f => ({ ...f, note: e.target.value }))} />
              </div>
            </div>
            {error && <div className="form-error" role="alert">{error}</div>}
            <div className="actions-end">
              <button type="button" className="btn-ghost" onClick={closeModal}>Never mind</button>
              <button type="submit" className="btn-violet" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button>
            </div>
          </form>
        </Modal>
      )}

      {payDebt && (
        <Modal title={payDebt.kind === 'lent' ? `Payment from ${payDebt.person}` : `Payment to ${payDebt.person}`} onClose={closePay}>
          <p style={{ margin: 0, color: '#6f6880', fontSize: 14 }}>Remaining: <strong style={{ color: '#241f2e' }}>{money(payDebt.remaining)}</strong></p>
          <form onSubmit={submitPayment} className="stack">
            <div>
              <label className="lbl" htmlFor="pay-amount">{payDebt.kind === 'lent' ? 'Amount received' : 'Amount paid'} ({settings.currencySymbol})</label>
              <input id="pay-amount" className="inp tnum" type="number" inputMode="numeric" autoFocus min="1" max={payDebt.remaining} required placeholder="0" value={payForm.amount} onChange={e => setPayForm(f => ({ ...f, amount: e.target.value }))} />
            </div>
            <div>
              <label className="lbl" htmlFor="pay-note">Note</label>
              <input id="pay-note" className="inp" type="text" maxLength={200} placeholder="First instalment" value={payForm.note} onChange={e => setPayForm(f => ({ ...f, note: e.target.value }))} />
            </div>
            {payError && <div className="form-error" role="alert">{payError}</div>}
            <div className="actions-end">
              <button type="button" className="btn-ghost" onClick={closePay}>Cancel</button>
              <button type="submit" className="btn-violet" disabled={paying}>{paying ? 'Recording…' : 'Record payment'}</button>
            </div>
          </form>
        </Modal>
      )}
    </>
  )
}
