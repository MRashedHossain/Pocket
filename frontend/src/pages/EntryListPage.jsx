import { useCallback, useEffect, useState } from 'react'
import api from '../api/client'
import PeriodPicker, { usePeriod } from '../components/PeriodPicker'
import EntryModal from '../components/EntryModal'
import LoadError from '../components/LoadError'
import RowActions from '../components/RowActions'
import { useToast } from '../components/Toast'
import { useConfirm } from '../components/ConfirmDialog'
import { useSettings } from '../contexts/SettingsContext'
import { todayISO } from '../lib/dates'
import { fmtDate, errMsg } from '../lib/format'
import { categoryColor } from '../lib/colors'
import { ENTRY_KINDS, entryPayload, plural } from '../lib/entryKinds'

function CategoryName({ color, name }) {
  return (
    <span className="cat-name">
      <span className="cat-swatch" style={{ background: color }} />
      {name}
    </span>
  )
}

// EntryListPage is the Expenses page (kind="expense") and the Income page
// (kind="income"): a month or day of entries, filterable by category, with
// add, edit, delete and undo.
export default function EntryListPage({ kind }) {
  const cfg = ENTRY_KINDS[kind]
  const [items, setItems] = useState([])
  const [cats, setCats] = useState([])
  const [catFilter, setCatFilter] = useState('')
  const [loadError, setLoadError] = useState(false)
  const period = usePeriod()
  const [modal, setModal] = useState(false)
  const [editing, setEditing] = useState(null)
  const toast = useToast()
  const confirm = useConfirm()
  const { money } = useSettings()

  const openAdd = () => { setEditing(null); setModal(true) }
  const openEdit = e => { setEditing(e); setModal(true) }
  const closeModal = () => { setModal(false); setEditing(null) }

  const load = useCallback(() => api.get(`${cfg.path}?${period.query}`)
    .then(r => { setItems(r.data); setLoadError(false) })
    .catch(() => setLoadError(true)), [cfg.path, period.query])
  const loadCats = useCallback(() => api.get(cfg.catsPath)
    .then(r => setCats(r.data || [])).catch(() => {}), [cfg.catsPath])
  useEffect(() => { load() }, [load])
  useEffect(() => { loadCats() }, [loadCats])

  const del = async e => {
    const ok = await confirm({
      title: `Delete this ${cfg.deleteNoun}?`,
      message: `${money(e.amount)} · ${e.category} on ${fmtDate(e.date)}`,
      confirmLabel: 'Delete', danger: true,
    })
    if (!ok) return false
    try {
      await api.delete(`${cfg.path}/${e.id}`)
      load()
      toast.success(cfg.deleted, {
        action: {
          label: 'Undo',
          onClick: async () => {
            try {
              await api.post(cfg.path, entryPayload(cfg, e))
              load()
            } catch (err) { toast.error(errMsg(err, `Could not restore the ${cfg.deleteNoun}`)) }
          },
        },
      })
      return true
    } catch (err) {
      toast.error(errMsg(err, `Could not delete the ${cfg.deleteNoun}`))
      return false
    }
  }

  const colorFor = cat => categoryColor(cats, cat, cfg.colorFallback)

  const visible = catFilter ? items.filter(e => e.category === catFilter) : items
  const catTotal = visible.reduce((sum, e) => sum + e.amount, 0)
  const timelineLabel = period.isDay
    ? period.label
    : `${fmtDate(`${period.month}-01`)} – ${fmtDate(todayISO())}`
  const columns = cfg.hasMethod ? 6 : 5
  const entryName = e => `${e.category} on ${fmtDate(e.date)}`

  return (
    <>
      <div className="page-topbar">
        <div className="page-title">
          <h1 className="page-h1">{cfg.heading}</h1>
          <p className="page-sub">{plural(visible.length, cfg.countNoun)} · {period.label}{catFilter ? ` · ${catFilter}` : ''}</p>
        </div>
        <div className="topbar-controls">
          {cats.length > 0 && (
            <select className="inp filter-select" aria-label={cfg.filterLabel} value={catFilter} onChange={e => setCatFilter(e.target.value)}>
              <option value="">{cfg.allCats}</option>
              {cats.map(c => <option key={c.id} value={c.name}>{c.name}</option>)}
            </select>
          )}
          <PeriodPicker period={period} />
        </div>
        <button className="btn-violet page-add" onClick={openAdd}>{cfg.addLabel}</button>
      </div>

      {loadError ? <LoadError what={cfg.loadWhat} onRetry={load} /> : (
        <div className="card table-wrap flush">
          <table className="pocket-table" style={{ minWidth: cfg.minWidth }}>
            <thead>
              <tr>
                <th>Date</th><th>{cfg.catLabel}</th><th>Note</th>{cfg.hasMethod && <th>Method</th>}<th className="ta-right">Amount</th><th />
              </tr>
            </thead>
            <tbody>
              {catFilter && visible.length > 0 && (
                <tr className="category-overview-row">
                  <td data-label="Timeline" className="cell-meta ink-plum">{timelineLabel}</td>
                  <td data-label={cfg.catLabel} className="cell-title"><CategoryName color={colorFor(catFilter)} name={catFilter} /></td>
                  <td data-label="Note" className="cell-meta cell-sep cell-last ink-plum">{plural(visible.length, cfg.countNoun)}</td>
                  {cfg.hasMethod && <td data-label="Method" />}
                  <td data-label={cfg.totalLabel} className="tnum cell-amount">{money(catTotal)}</td>
                  <td data-label="" />
                </tr>
              )}
              {visible.length === 0 ? (
                <tr><td colSpan={columns} className="table-empty">{cfg.emptyAll} {catFilter ? cfg.emptyIn(catFilter) : ''}{period.noun}</td></tr>
              ) : visible.map(e => (
                <tr key={e.id} className="entry-row">
                  <td data-label="Date" className="cell-meta muted text-sm">{fmtDate(e.date)}</td>
                  <td data-label={cfg.catLabel} className="cell-title"><CategoryName color={colorFor(e.category)} name={e.category} /></td>
                  <td data-label="Note" className="cell-meta cell-sep cell-last muted">{e.note || null}</td>
                  {cfg.hasMethod && <td data-label="Method" className="cell-meta cell-sep muted">{e.method}</td>}
                  <td data-label="Amount" className={`tnum cell-amount entry-amount ${cfg.amountClass}`}>{money(e.amount)}</td>
                  <td data-label="" className="cell-actions">
                    <RowActions name={entryName(e)} onEdit={() => openEdit(e)} onDelete={() => del(e)} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {modal && (
        <EntryModal kind={kind} entry={editing} cats={cats} onClose={closeModal}
          onCategoryCreated={loadCats}
          onDelete={async e => { if (await del(e)) closeModal() }}
          onSaved={() => { closeModal(); load() }} />
      )}
    </>
  )
}
