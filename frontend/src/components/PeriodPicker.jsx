import { useState } from 'react'
import DateField from './DateField'
import Modal from './Modal'
import { todayISO, thisMonthISO } from '../lib/dates'
import { fmtDate, fmtMonth, fmtShort } from '../lib/format'

// usePeriod holds the Month/Day selection for a page and derives everything a
// caller needs from it: the API query fragment (`month=…` or `date=…`), a full
// label ("August 2026" / "29 August 2026") and a short one ("Aug" / "Aug 29").
export function usePeriod() {
  const [view, setView] = useState('month') // 'month' | 'day'
  const [month, setMonth] = useState(thisMonthISO)
  const [day, setDay] = useState(todayISO)

  const isDay = view === 'day'
  const label = isDay ? fmtDate(day) : fmtMonth(month)
  const shortLabel = fmtShort(isDay ? day : month)

  return {
    view, setView, month, setMonth, day, setDay,
    isDay,
    query: isDay ? `date=${day}` : `month=${month}`,
    label,
    shortLabel,
    noun: isDay ? 'that day' : 'this month',
  }
}

function PeriodControls({ period }) {
  const { view, setView, month, setMonth, day, setDay, isDay } = period
  return (
    <>
      <div className="period-seg" role="group" aria-label="Filter range">
        {['month', 'day'].map(v => (
          <button key={v} type="button" aria-pressed={view === v}
            className={view === v ? 'on' : ''} onClick={() => setView(v)}>
            {v}
          </button>
        ))}
      </div>
      {isDay ? (
        <DateField className="inp period-input" label="Day" value={day} onChange={v => { if (v) setDay(v) }} />
      ) : (
        <input type="month" className="inp period-input" aria-label="Month" value={month}
          onChange={e => e.target.value && setMonth(e.target.value)} />
      )}
    </>
  )
}

// On wide screens the Month/Day toggle and the field sit inline. On a phone
// they'd take two rows of the header, so a single "Dec 2026 ▾" button stands
// in for them and opens the same controls in a sheet. CSS picks which shows.
export default function PeriodPicker({ period }) {
  const [open, setOpen] = useState(false)
  const compact = period.isDay
    ? period.label.replace(/^(\d+) (\w{3})\w* /, '$1 $2 ')
    : period.label.replace(/^(\w{3})\w* /, '$1 ')
  return (
    <>
      <div className="period-picker period-full">
        <PeriodControls period={period} />
      </div>
      <button type="button" className="inp period-compact" onClick={() => setOpen(true)}
        aria-haspopup="dialog" aria-expanded={open}>
        <span>{compact}<span className="sr-only">, change period</span></span>
        <svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round"><polyline points="6 9 12 15 18 9" /></svg>
      </button>
      {open && (
        <Modal title="Show" onClose={() => setOpen(false)}>
          <div className="period-picker period-in-sheet">
            <PeriodControls period={period} />
          </div>
          <div className="modal-actions">
            <button type="button" className="btn-violet" onClick={() => setOpen(false)}>Done</button>
          </div>
        </Modal>
      )}
    </>
  )
}
