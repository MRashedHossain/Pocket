import { useEffect, useState } from 'react'
import api from '../api/client'
import Modal from '../components/Modal'
import { useToast } from '../components/Toast'
import { useConfirm } from '../components/ConfirmDialog'
import { useSettings } from '../contexts/SettingsContext'
import { errMsg } from '../lib/format'
import RowActions from '../components/RowActions'

const TYPES = ['cash', 'bank', 'mobile_banking', 'card']
const TYPE_COLORS = { cash: '#f9a825', bank: '#2f9bff', mobile_banking: '#0fb3a3', card: '#7b5cf0' }
const TYPE_BG = { cash: '#fff1cc', bank: '#ddeeff', mobile_banking: '#dcf7ea', card: '#eae1ff' }

export default function Accounts() {
  const toast = useToast()
  const confirm = useConfirm()
  const { money, settings } = useSettings()
  const [accounts, setAccounts] = useState([])
  const [modal, setModal] = useState(false)
  const [form, setForm] = useState({ name: '', type: 'cash', balance: '', note: '' })
  const [saving, setSaving] = useState(false)
  const [editAccount, setEditAccount] = useState(null)
  const [editForm, setEditForm] = useState({ name: '', type: 'cash', note: '', dir: 'add', amount: '' })
  const [editSaving, setEditSaving] = useState(false)
  const [editError, setEditError] = useState('')

  const load = () => api.get('/accounts').then(r => setAccounts(r.data)).catch(() => {})
  useEffect(() => { load() }, [])

  const submit = async e => {
    e.preventDefault()
    if (saving) return
    setSaving(true)
    try {
      await api.post('/accounts', { ...form, balance: Number(form.balance) })
      setModal(false); setForm({ name: '', type: 'cash', balance: '', note: '' }); load()
    } finally { setSaving(false) }
  }

  const openEdit = (a, dir = 'add') => {
    setEditAccount(a)
    setEditForm({ name: a.name, type: a.type, note: a.note || '', dir, amount: '' })
    setEditError('')
  }

  const submitEdit = async e => {
    e.preventDefault()
    if (editSaving) return
    setEditError('')
    const amt = Math.floor(Number(editForm.amount)) || 0
    if (amt > 0 && editForm.dir === 'spend' && amt > editAccount.balance) {
      setEditError('That would take the balance below zero.'); return
    }
    setEditSaving(true)
    try {
      await api.patch(`/accounts/${editAccount.id}`, {
        name: editForm.name,
        type: editForm.type,
        note: editForm.note,
      })
      // The server adds the change to the balance it holds (balance + delta),
      // so two adjustments from two tabs both count.
      if (amt > 0) {
        await api.post(`/accounts/${editAccount.id}/adjust`, { delta: editForm.dir === 'spend' ? -amt : amt })
      }
      setEditAccount(null); load()
    } catch (err) {
      setEditError(errMsg(err, 'Could not update account'))
      load()
    } finally { setEditSaving(false) }
  }

  const del = async id => {
    if (!await confirm({ title: 'Delete this account?', confirmLabel: 'Delete', danger: true })) return
    try {
      await api.delete(`/accounts/${id}`); load()
      toast.success('Account deleted')
    } catch (err) { toast.error(errMsg(err, 'Could not delete account')) }
  }

  const total = accounts.reduce((s, a) => s + a.balance, 0)

  return (
    <>
      <div className="page-topbar">
        <div className="page-title">
          <h1 className="page-h1">Accounts & Wallets</h1>
          <p className="page-sub">{accounts.length} accounts · {money(total)} total</p>
        </div>
        <button className="btn-violet page-add" onClick={() => setModal(true)}>+ Add account</button>
      </div>

      {accounts.length === 0 ? (
        <p className="muted">No accounts yet. Add your cash, bank, or mobile banking accounts.</p>
      ) : (
        <div className="entity-grid">
          {accounts.map(a => (
            <div key={a.id} className="card">
              <div className="entity-card-head">
                <div className="title-block row-center-12">
                  <span style={{ width: 42, height: 42, borderRadius: 12, background: TYPE_BG[a.type] || '#f0e5d7', display: 'grid', placeItems: 'center', fontSize: 18, color: TYPE_COLORS[a.type] || '#6f6880', flexShrink: 0 }}>
                    {a.type === 'cash' ? '💵' : a.type === 'bank' ? '🏦' : a.type === 'mobile_banking' ? '📱' : '💳'}
                  </span>
                  <div style={{ minWidth: 0 }}>
                    <div style={{ fontWeight: 700, fontFamily: '"Bricolage Grotesque"', fontSize: 16, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{a.name}</div>
                    <div style={{ fontSize: 12.5, color: '#6f6880', fontWeight: 700, textTransform: 'capitalize' }}>{a.type.replace('_', ' ')}</div>
                  </div>
                </div>
                <RowActions variant="card" name={a.name} onEdit={() => openEdit(a)} onDelete={() => del(a.id)} />
              </div>
              <div className="figure" style={{ fontSize: 30 }}>{money(a.balance)}</div>
              {a.note && <p style={{ fontSize: 13, color: '#6f6880', margin: '8px 0 0' }}>{a.note}</p>}
              <div style={{ display: 'flex', gap: 10, marginTop: 18 }}>
                <button className="btn-ghost btn-flex" onClick={() => openEdit(a, 'add')}>+ Add money</button>
                <button className="btn-ghost btn-flex" onClick={() => openEdit(a, 'spend')}>− Spend</button>
              </div>
            </div>
          ))}
        </div>
      )}

      {modal && (
        <Modal title="Add account" onClose={() => setModal(false)}>
          <form onSubmit={submit} className="stack">
            <div>
              <label className="lbl" htmlFor="acc-name">Name</label>
              <input id="acc-name" className="inp" type="text" placeholder="bKash" required value={form.name} onChange={e => setForm(f => ({ ...f, name: e.target.value }))} />
            </div>
            <div>
              <label className="lbl" htmlFor="acc-type">Type</label>
              <select id="acc-type" className="inp" value={form.type} onChange={e => setForm(f => ({ ...f, type: e.target.value }))}>
                {TYPES.map(t => <option key={t} value={t}>{t.replace('_', ' ')}</option>)}
              </select>
            </div>
            <div>
              <label className="lbl" htmlFor="acc-balance">Opening balance ({settings.currencySymbol})</label>
              <input id="acc-balance" className="inp tnum" inputMode="numeric" type="number" min="0" placeholder="0" value={form.balance} onChange={e => setForm(f => ({ ...f, balance: e.target.value }))} />
            </div>
            <div>
              <label className="lbl" htmlFor="acc-note">Note</label>
              <input id="acc-note" className="inp" type="text" placeholder="Personal MFS" value={form.note} onChange={e => setForm(f => ({ ...f, note: e.target.value }))} />
            </div>
            <div className="actions-end">
              <button type="button" className="btn-ghost" onClick={() => setModal(false)}>Never mind</button>
              <button type="submit" className="btn-violet" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button>
            </div>
          </form>
        </Modal>
      )}

      {editAccount && (
        <Modal title={`Edit ${editAccount.name}`} onClose={() => setEditAccount(null)}>
          <form onSubmit={submitEdit} className="stack">
            <div>
              <label className="lbl" htmlFor="acc-edit-name">Name</label>
              <input id="acc-edit-name" className="inp" type="text" required value={editForm.name} onChange={e => setEditForm(f => ({ ...f, name: e.target.value }))} />
            </div>
            <div>
              <label className="lbl" htmlFor="acc-edit-type">Type</label>
              <select id="acc-edit-type" className="inp" value={editForm.type} onChange={e => setEditForm(f => ({ ...f, type: e.target.value }))}>
                {TYPES.map(t => <option key={t} value={t}>{t.replace('_', ' ')}</option>)}
              </select>
            </div>
            <div>
              <label className="lbl" htmlFor="acc-edit-note">Note</label>
              <input id="acc-edit-note" className="inp" type="text" placeholder="Personal MFS" value={editForm.note} onChange={e => setEditForm(f => ({ ...f, note: e.target.value }))} />
            </div>
            <div>
              <label className="lbl" htmlFor="acc-edit-amount">Adjust balance — current {money(editAccount.balance)}</label>
              <div className="row-8">
                <select className="inp" aria-label="Add or spend" style={{ flex: '0 0 110px' }} value={editForm.dir} onChange={e => setEditForm(f => ({ ...f, dir: e.target.value }))}>
                  <option value="add">Add</option>
                  <option value="spend">Spend</option>
                </select>
                <input id="acc-edit-amount" className="inp tnum" type="number" inputMode="numeric" min="0" step="1" placeholder="0" value={editForm.amount} onChange={e => setEditForm(f => ({ ...f, amount: e.target.value }))} />
              </div>
              <p style={{ margin: '6px 0 0', color: '#6f6880', fontSize: 12 }}>Leave at 0 to keep the balance unchanged.</p>
            </div>
            {editError && <div className="form-error" role="alert">{editError}</div>}
            <div className="actions-end">
              <button type="button" className="btn-ghost" onClick={() => setEditAccount(null)}>Never mind</button>
              <button type="submit" className="btn-violet" disabled={editSaving}>{editSaving ? 'Saving…' : 'Save'}</button>
            </div>
          </form>
        </Modal>
      )}
    </>
  )
}
