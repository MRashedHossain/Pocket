import { useEffect, useState } from 'react'
import api from '../api/client'
import Modal from '../components/Modal'
import { usePagedList } from '../lib/usePagedList'
import LoadMore from '../components/LoadMore'
import { useToast } from '../components/Toast'
import { useConfirm } from '../components/ConfirmDialog'
import { useSettings } from '../contexts/SettingsContext'
import { errMsg } from '../lib/format'
import { colorAt } from '../lib/colors'
import RowActions from '../components/RowActions'


// A debit takes money out of the pot; a credit puts money in. Net = credits − debits.
// Debit is the default — anything not explicitly "credit" counts as debit.
const isDebit = c => c.kind !== 'credit'

function initials(name) {
  return String(name).split(/\s+/).filter(Boolean).slice(0, 2).map(w => w[0].toUpperCase()).join('')
}

export default function Projects() {
  const toast = useToast()
  const confirm = useConfirm()
  const { money, settings } = useSettings()
  const { items: projects, load, loadMore, hasMore, loadingMore } = usePagedList('/projects')
  const [modal, setModal] = useState(null)
  const [editingId, setEditingId] = useState(null)
  const [form, setForm] = useState({ name: '', target: '', note: '' })
  const [addMemberProject, setAddMemberProject] = useState(null)
  const [memberName, setMemberName] = useState('')
  const [memberError, setMemberError] = useState('')
  const [memberLoading, setMemberLoading] = useState(false)
  const [detailId, setDetailId] = useState(null)
  const [contribProject, setContribProject] = useState(null)
  const [contribEditId, setContribEditId] = useState(null)
  const [contribForm, setContribForm] = useState({ member: '', amount: '', kind: 'debit', txn: '', note: '' })
  const [contribError, setContribError] = useState('')
  const [contribLoading, setContribLoading] = useState(false)
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)

  // The list carries totals only; the detail modal loads the contributions.
  const [detailData, setDetailData] = useState(null)
  const loadDetail = id => api.get(`/projects/${id}`)
    .then(r => setDetailData(r.data))
    .catch(err => toast.error(errMsg(err, 'Could not load the contributions')))
  useEffect(() => { load() }, [load])
  useEffect(() => {
    setDetailData(null)
    if (detailId) loadDetail(detailId)
  }, [detailId]) // eslint-disable-line react-hooks/exhaustive-deps
  // After a contribution changes: refresh totals, and the open detail.
  const reloadAll = () => { load(); if (detailId) loadDetail(detailId) }

  const openAdd = () => { setEditingId(null); setForm({ name: '', target: '', note: '' }); setError(''); setModal('new') }
  const openEdit = p => { setEditingId(p.id); setForm({ name: p.name, target: String(p.target || ''), note: p.note || '' }); setError(''); setModal('new') }
  const closeModal = () => { setModal(null); setEditingId(null); setForm({ name: '', target: '', note: '' }) }

  const submit = async e => {
    e.preventDefault()
    if (saving) return
    setError(''); setSaving(true)
    try {
      const payload = { ...form, target: Number(form.target) || 0 }
      if (editingId) await api.patch(`/projects/${editingId}`, payload)
      else await api.post('/projects', payload)
      closeModal(); load()
    } catch (err) {
      setError(err.response?.data?.error?.message || (editingId ? 'Could not update project' : 'Could not create project'))
    } finally { setSaving(false) }
  }

  const del = async id => {
    if (!await confirm({ title: 'Delete this project?', message: 'Its members and contributions are deleted too.', confirmLabel: 'Delete', danger: true })) return
    try {
      await api.delete(`/projects/${id}`); load()
      toast.success('Project deleted')
    } catch (err) { toast.error(errMsg(err, 'Could not delete project')) }
  }

  const openAddMember = (project) => {
    setAddMemberProject(project)
    setMemberName('')
    setMemberError('')
  }

  const submitAddMember = async e => {
    e.preventDefault()
    setMemberError('')
    setMemberLoading(true)
    try {
      // Members are names on the pot, not Pocket accounts.
      const name = memberName.trim()
      await api.post(`/projects/${addMemberProject.id}/members`, { name })
      setAddMemberProject(null)
      load()
      toast.success(`${name} added`)
    } catch (err) {
      setMemberError(errMsg(err, 'Could not add member'))
    } finally {
      setMemberLoading(false)
    }
  }

  const openContribute = (project) => {
    setContribProject(project)
    setContribEditId(null)
    setContribForm({ member: project.members?.[0] || '', amount: '', kind: 'debit', txn: '', note: '' })
    setContribError('')
  }

  const openEditContribution = (project, contrib) => {
    setContribProject(project)
    setContribEditId(contrib.id)
    setContribForm({ member: contrib.member, amount: String(contrib.amount), kind: contrib.kind === 'credit' ? 'credit' : 'debit', txn: contrib.txn, note: contrib.note || '' })
    setContribError('')
  }

  const closeContribute = () => { setContribProject(null); setContribEditId(null) }

  const submitContribute = async e => {
    e.preventDefault()
    if (contribLoading) return
    setContribError('')
    setContribLoading(true)
    try {
      const payload = {
        member: contribForm.member,
        amount: Number(contribForm.amount) || 0,
        kind: contribForm.kind,
        txn: contribForm.txn,
        note: contribForm.note,
      }
      if (contribEditId) {
        await api.patch(`/projects/${contribProject.id}/contributions/${contribEditId}`, payload)
      } else {
        await api.post(`/projects/${contribProject.id}/contributions`, payload)
      }
      closeContribute()
      reloadAll()
    } catch (err) {
      setContribError(err.response?.data?.error?.message || (contribEditId ? 'Could not update' : 'Could not add money'))
    } finally {
      setContribLoading(false)
    }
  }

  const delContribution = async (projectId, contribId) => {
    if (!await confirm({ title: 'Delete this contribution?', confirmLabel: 'Delete', danger: true })) return
    try {
      await api.delete(`/projects/${projectId}/contributions/${contribId}`)
      reloadAll()
      toast.success('Contribution deleted')
    } catch (err) {
      toast.error(errMsg(err, 'Could not delete contribution'))
    }
  }

  const removeMember = async (projectId, member) => {
    const members = await api.get(`/projects/${projectId}/members`)
    const m = members.data.find(m => m.name === member)
    if (!m) return
    try {
      await api.delete(`/projects/${projectId}/members/${m.id}`)
      load()
      toast.success(`${member} removed`)
    } catch (err) {
      toast.error(errMsg(err, 'Cannot remove member'))
    }
  }

  const detail = detailId && detailData?.id === detailId ? detailData : null

  return (
    <>
      <div className="page-topbar">
        <div className="page-title">
          <h1 className="page-h1">Projects</h1>
          <p className="page-sub">{projects.length} pot{projects.length !== 1 ? 's' : ''}</p>
        </div>
        <button className="btn-violet page-add" onClick={openAdd}>+ New pot</button>
      </div>

      {projects.length === 0 ? (
        <p className="muted">No shared pots yet. Create one for a trip, event, or group goal.</p>
      ) : (
        <div className="entity-grid">
          {projects.map((p, idx) => {
            const total = p.total ?? 0
            const pct = p.target > 0 ? Math.min(Math.round(Math.max(total, 0) / p.target * 100), 100) : 0
            const color = colorAt(idx, 1)
            return (
              <div key={p.id} className="card">
                <div className="entity-card-head">
                  <div className="title-block">
                    <button
                      type="button"
                      onClick={() => setDetailId(p.id)}
                      title="View contributions"
                      style={{ background: 'none', border: 0, padding: 0, textAlign: 'left', cursor: 'pointer', fontWeight: 700, fontFamily: '"Bricolage Grotesque"', fontSize: 17, lineHeight: 1.25, color: '#7b5cf0', textDecoration: 'underline', textUnderlineOffset: 3 }}
                    >{p.name}</button>
                    {p.note && <div style={{ fontSize: 13, color: '#6f6880', marginTop: 3 }}>{p.note}</div>}
                  </div>
                  <RowActions variant="card" name={p.name} onEdit={() => openEdit(p)} onDelete={() => del(p.id)} />
                </div>
                {p.target > 0 && (
                  <>
                    <div style={{ height: 8, background: '#f0e5d7', borderRadius: 999, overflow: 'hidden', marginBottom: 8 }}>
                      <div style={{ height: 8, background: color, borderRadius: 999, width: `${pct}%`, transition: 'width 0.3s' }} />
                    </div>
                    <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 13, color: '#6f6880', marginBottom: 12 }}>
                      <span className="tnum">{money(total)} raised</span>
                      <span className="tnum strong-ink">{money(p.target)} · {pct}%</span>
                    </div>
                  </>
                )}
                {!(p.target > 0) && (
                  <div style={{ fontSize: 13, color: '#6f6880', marginBottom: 12 }}>
                    <span className="tnum strong-ink">{money(total)}</span> raised
                  </div>
                )}
                <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', alignItems: 'center' }}>
                  {(p.members || []).map((m) => (
                    <span key={m} style={{ background: '#f0e5d7', color: '#241f2e', borderRadius: 999, padding: '4px 10px', fontSize: 12.5, fontWeight: 700, display: 'flex', alignItems: 'center', gap: 6 }}>
                      <span style={{ width: 18, height: 18, borderRadius: '50%', background: '#e2d4bf', display: 'grid', placeItems: 'center', fontSize: 11, flexShrink: 0 }} aria-hidden="true">{initials(m)}</span>
                      {m}
                      <button type="button" className="chip-x" onClick={() => removeMember(p.id, m)} title={`Remove ${m}`} aria-label={`Remove ${m}`}>×</button>
                    </span>
                  ))}
                  <button type="button" className="chip-add" onClick={() => openAddMember(p)} aria-label={`Add member to ${p.name}`}>+ Add</button>
                </div>
                <button
                  type="button"
                  onClick={() => setDetailId(p.id)}
                  style={{ marginTop: 12, width: '100%', minHeight: 36, fontSize: 13, fontWeight: 700, background: '#f4efff', color: '#5b3fd6', border: 0, borderRadius: 999, cursor: 'pointer' }}
                >View {p.contributionCount ?? 0} contribution{p.contributionCount !== 1 ? 's' : ''}</button>
                <button className="btn-violet" onClick={() => openContribute(p)} style={{ marginTop: 8, width: '100%', minHeight: 38, fontSize: 13.5 }}>+ Add money</button>
              </div>
            )
          })}
        </div>
      )}
      {hasMore && <LoadMore busy={loadingMore} onClick={loadMore} what="pots" />}

      {modal === 'new' && (
        <Modal title={editingId ? 'Edit pot' : 'Open a new pot'} onClose={closeModal}>
          <form onSubmit={submit} className="stack">
            <div>
              <label className="lbl" htmlFor="pot-name">Name</label>
              <input id="pot-name" className="inp" type="text" placeholder="Sylhet trip" required value={form.name} onChange={e => setForm(f => ({ ...f, name: e.target.value }))} />
            </div>
            <div>
              <label className="lbl" htmlFor="pot-target">Target ({settings.currencySymbol}, 0 = open-ended)</label>
              <input id="pot-target" className="inp tnum" inputMode="numeric" type="number" min="0" placeholder="0" value={form.target} onChange={e => setForm(f => ({ ...f, target: e.target.value }))} />
            </div>
            <div>
              <label className="lbl" htmlFor="pot-note">Note</label>
              <input id="pot-note" className="inp" type="text" placeholder="Four families, three nights" value={form.note} onChange={e => setForm(f => ({ ...f, note: e.target.value }))} />
            </div>
            {error && <div className="form-error">{error}</div>}
            <div className="actions-end">
              <button type="button" className="btn-ghost" onClick={closeModal}>Never mind</button>
              <button type="submit" className="btn-violet" disabled={saving}>{saving ? 'Saving…' : editingId ? 'Save changes' : 'Create pot'}</button>
            </div>
          </form>
        </Modal>
      )}

      {detail && (
        <Modal title={detail.name} onClose={() => setDetailId(null)}>
          {(() => {
            const rows = [...(detail.contributions || [])].sort((a, b) => (b.date || '').localeCompare(a.date || ''))
            const credit = rows.filter(c => !isDebit(c)).reduce((s, c) => s + c.amount, 0)
            const debit = rows.filter(isDebit).reduce((s, c) => s + c.amount, 0)
            const total = credit - debit
            return (
              <div className="stack-tight">
                {detail.note && <div className="muted text-13">{detail.note}</div>}
                <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                  <span className="stat-pill credit"><em>Credit</em><b className="tnum">{money(credit)}</b></span>
                  <span className="stat-pill debit"><em>Debit</em><b className="tnum">{money(debit)}</b></span>
                  <span className="stat-pill net"><em>Net{detail.target > 0 ? ` / ${money(detail.target)}` : ''}</em><b className="tnum">{money(total)}</b></span>
                </div>
                <div style={{ fontSize: 13, color: '#6f6880' }}>{rows.length} contribution{rows.length !== 1 ? 's' : ''}</div>
                {rows.length === 0 ? (
                  <p style={{ color: '#6f6880', fontSize: 14, margin: 0 }}>No contributions yet.</p>
                ) : (
                  <div style={{ maxHeight: 320, overflowY: 'auto', border: '1px solid #f0e5d7', borderRadius: 12 }}>
                    <table className="pocket-table">
                      <thead>
                        <tr>
                          <th>Member</th>
                          <th>Type</th>
                          <th>Reference</th>
                          <th className="ta-right">Amount</th>
                          <th className="ta-right">Date</th>
                          <th className="ta-right">Actions</th>
                        </tr>
                      </thead>
                      <tbody>
                        {rows.map(c => (
                          <tr key={c.id}>
                            <td>{c.member}</td>
                            <td><span className={`kind-badge ${isDebit(c) ? 'debit' : 'credit'}`}>{isDebit(c) ? 'Debit' : 'Credit'}</span></td>
                            <td className="muted">
                              {c.txn}
                              {c.note && <div style={{ fontSize: 12, color: '#6f6880', marginTop: 2 }}>{c.note}</div>}
                            </td>
                            <td className="tnum" style={{ fontWeight: 700, color: isDebit(c) ? '#c23a1e' : '#0f9d84' }}>
                              {isDebit(c) ? '−' : '+'}{money(c.amount)}
                            </td>
                            <td className="tnum muted">{c.date}</td>
                            <td style={{ textAlign: 'right', whiteSpace: 'nowrap' }}>
                              <RowActions variant="inline" name={`${c.member} contribution`}
                                onEdit={() => openEditContribution(detail, c)} onDelete={() => delContribution(detail.id, c.id)} />
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
                <div className="actions-end">
                  <button type="button" className="btn-ghost" onClick={() => setDetailId(null)}>Close</button>
                  <button type="button" className="btn-violet" onClick={() => openContribute(detail)}>+ Add money</button>
                </div>
              </div>
            )
          })()}
        </Modal>
      )}

      {contribProject && (
        <Modal title={contribEditId ? `Edit contribution · ${contribProject.name}` : `Add money to ${contribProject.name}`} onClose={closeContribute}>
          <form onSubmit={submitContribute} className="stack">
            <div>
              <label className="lbl" htmlFor="contrib-member">Member</label>
              <select id="contrib-member" className="inp" required value={contribForm.member}
                onChange={e => setContribForm(f => ({ ...f, member: e.target.value }))}>
                {[...new Set([...(contribProject.members || []), contribForm.member].filter(Boolean))].map(m => <option key={m} value={m}>{m}</option>)}
              </select>
            </div>
            <div>
              <span className="lbl" id="contrib-kind-label">Type</span>
              <div className="kind-toggle" role="group" aria-labelledby="contrib-kind-label">
                <button type="button" aria-pressed={contribForm.kind === 'credit'}
                  className={contribForm.kind === 'credit' ? 'is-active credit' : ''}
                  onClick={() => setContribForm(f => ({ ...f, kind: 'credit' }))}>Credit (money in)</button>
                <button type="button" aria-pressed={contribForm.kind === 'debit'}
                  className={contribForm.kind === 'debit' ? 'is-active debit' : ''}
                  onClick={() => setContribForm(f => ({ ...f, kind: 'debit' }))}>Debit (money out)</button>
              </div>
            </div>
            <div>
              <label className="lbl" htmlFor="contrib-amount">Amount ({settings.currencySymbol})</label>
              <input id="contrib-amount" className="inp tnum" inputMode="numeric" type="number" min="1" required placeholder="500"
                value={contribForm.amount} onChange={e => setContribForm(f => ({ ...f, amount: e.target.value }))} />
            </div>
            <div>
              <label className="lbl" htmlFor="contrib-ref">Reference (bKash / bank txn)</label>
              <input id="contrib-ref" className="inp" type="text" required placeholder="TXN123ABC"
                value={contribForm.txn} onChange={e => setContribForm(f => ({ ...f, txn: e.target.value }))} />
            </div>
            <div>
              <label className="lbl" htmlFor="contrib-note">Note (optional)</label>
              <input id="contrib-note" className="inp" type="text" placeholder="What was this for?"
                value={contribForm.note} onChange={e => setContribForm(f => ({ ...f, note: e.target.value }))} />
            </div>
            {contribError && (
              <div className="form-error">{contribError}</div>
            )}
            <div className="actions-end">
              <button type="button" className="btn-ghost" onClick={closeContribute}>Cancel</button>
              <button type="submit" className="btn-violet" disabled={contribLoading}>{contribLoading ? 'Saving…' : contribEditId ? 'Save changes' : 'Add money'}</button>
            </div>
          </form>
        </Modal>
      )}

      {addMemberProject && (
        <Modal title={`Add member to ${addMemberProject.name}`} onClose={() => setAddMemberProject(null)}>
          <form onSubmit={submitAddMember} className="stack">
            <div>
              <label className="lbl" htmlFor="member-name">Name</label>
              <input id="member-name" className="inp" type="text" placeholder="Farhana" required maxLength={60} autoFocus
                value={memberName} onChange={e => { setMemberName(e.target.value); setMemberError('') }} />
              <p style={{ margin: '6px 0 0', fontSize: 12.5, color: '#6f6880' }}>Anyone sharing the pot. They don’t need a Pocket account.</p>
            </div>
            {memberError && (
              <div className="form-error" role="alert">{memberError}</div>
            )}
            <div className="actions-end">
              <button type="button" className="btn-ghost" onClick={() => setAddMemberProject(null)}>Cancel</button>
              <button type="submit" className="btn-violet" disabled={memberLoading}>{memberLoading ? 'Adding…' : 'Add member'}</button>
            </div>
          </form>
        </Modal>
      )}
    </>
  )
}
