import { useEffect, useState } from 'react'
import api from '../api/client'
import PeriodPicker, { usePeriod } from '../components/PeriodPicker'
import EntryModal from '../components/EntryModal'
import TrendChart from '../components/TrendChart'
import LoadError from '../components/LoadError'
import { Link } from 'react-router-dom'
import { useSettings } from '../contexts/SettingsContext'
import { consumeAddExpensePopup } from '../landing'
import { colorAt, DANGER } from '../lib/colors'


function StatCard({ label, value, sub, bg, ink, subColor }) {
  return (
    <div style={{ background: bg, borderRadius: 18, padding: '14px 16px', display: 'flex', flexDirection: 'column', gap: 4 }}>
      <div style={{ fontSize: 11, fontWeight: 800, color: ink, letterSpacing: '0.06em', textTransform: 'uppercase', fontFamily: '"Bricolage Grotesque"' }}>{label}</div>
      <div className="figure">{value}</div>
      <div style={{ fontSize: 12, color: subColor }}>{sub}</div>
    </div>
  )
}

function DonutChart({ segments, label, total, fmt }) {
  // Long names are truncated; hover shows the title, a tap shows it in full.
  const [full, setFull] = useState(null)
  const r = 52, cx = 70, cy = 70, circ = 2 * Math.PI * r
  let offset = 0
  const segs = (segments || []).map(s => {
    const dash = (s.pct / 100) * circ
    const seg = { ...s, dash, offset: -offset }
    offset += dash
    return seg
  })
  return (
    <div className="donut-chart">
      <div className="donut-ring">
        <svg viewBox="0 0 140 140" style={{ width: '100%', height: '100%', display: 'block' }}>
          <circle cx={cx} cy={cy} r={r} fill="none" stroke="#f2ebe1" strokeWidth="15" />
          <g transform={`rotate(-90 ${cx} ${cy})`}>
            {segs.map((s, i) => (
              <circle key={i} cx={cx} cy={cy} r={r} fill="none"
                stroke={s.color} strokeWidth="15" strokeLinecap="round"
                strokeDasharray={`${s.dash} ${circ}`} strokeDashoffset={s.offset} />
            ))}
          </g>
        </svg>
        <div style={{ position: 'absolute', inset: 0, display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 2 }}>
          <div style={{ fontSize: 11, fontWeight: 800, color: '#6f6880', letterSpacing: '0.08em', textTransform: 'uppercase' }}>{label}</div>
          <div className="tnum" style={{ fontFamily: '"Bricolage Grotesque"', fontWeight: 800, fontSize: 16, letterSpacing: '-0.03em' }}>{fmt(total)}</div>
        </div>
      </div>
      <div style={{ flex: '1 1 0', display: 'flex', flexDirection: 'column', gap: 8, minWidth: 0 }}>
        {segs.map((s, i) => (
          <div key={i} style={{ display: 'flex', alignItems: 'flex-start', gap: 8, fontSize: 13 }}>
            <span style={{ width: 9, height: 9, flex: 'none', borderRadius: 3, background: s.color, marginTop: 6 }} />
            <button type="button" className={`legend-name${full === i ? ' full' : ''}`} title={s.category}
              onClick={() => setFull(f => (f === i ? null : i))}>{s.category}</button>
            <span className="tnum" style={{ fontWeight: 700, flexShrink: 0 }}>{fmt(s.amount)}</span>
            <span className="tnum" style={{ width: 34, textAlign: 'right', color: '#6f6880', fontSize: 12, flexShrink: 0 }}>{s.pct}%</span>
          </div>
        ))}
      </div>
    </div>
  )
}

export default function Dashboard() {
  const [data, setData] = useState(null)
  const period = usePeriod()
  const [addOpen, setAddOpen] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const [loadError, setLoadError] = useState(false)
  const [trend, setTrend] = useState(null)
  const { settings, loaded, money: fmt } = useSettings()

  // Loading or reloading the homepage greets the user with the Add expense
  // popup, unless they turned that off in Settings. Waits for settings so the
  // popup doesn't flash open and shut; the landing flag is consumed either way.
  useEffect(() => {
    if (!loaded) return
    if (consumeAddExpensePopup() && settings.autoOpenAddExpense !== false) setAddOpen(true)
  }, [loaded]) // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    // Keep the previous numbers on screen while the new window loads — blanking
    // to a spinner on every month/day change felt slower than it was.
    let alive = true
    api.get(`/dashboard?${period.query}`)
      .then(r => { if (alive) { setData(r.data); setLoadError(false) } })
      .catch(() => { if (alive) setLoadError(true) })
    return () => { alive = false }
  }, [period.query, reloadKey])

  useEffect(() => {
    if (!loaded || !settings.showTrend) return
    let alive = true
    api.get('/dashboard/trend').then(r => { if (alive) setTrend(r.data.points) }).catch(() => {})
    return () => { alive = false }
  }, [loaded, settings.showTrend, reloadKey])

  const isDay = period.isDay
  const monthLabel = data?.label || period.label
  const shortMonth = period.shortLabel

  const expSegs = (data?.expenseByCategory || []).map((c, i) => ({ ...c, color: colorAt(i) }))
  const incSegs = (data?.incomeByCategory || []).map((c, i) => ({ ...c, color: colorAt(i) }))

  return (
    <>
      {addOpen && (
        <EntryModal kind="expense" onClose={() => setAddOpen(false)}
          onSaved={() => { setAddOpen(false); setReloadKey(k => k + 1) }} />
      )}
      <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
        <div style={{ flex: 1, minWidth: 0 }}>
          <h1 style={{ fontSize: 24, fontWeight: 800 }}>Dashboard</h1>
          <p style={{ margin: '2px 0 0', color: '#6f6880', fontSize: 13 }}>{monthLabel}</p>
        </div>
        <PeriodPicker period={period} />
      </div>

      {loadError && !data ? (
        <LoadError what="your dashboard" onRetry={() => setReloadKey(k => k + 1)} />
      ) : !data ? (
        <p className="muted">Loading…</p>
      ) : (
        <>
          <div className="stat-grid">
            <StatCard label="In your pocket" value={fmt(data.balance)} sub="All time net" bg="#dcf7ea" ink="#0b6b52" subColor="#0d7a5d" />
            <StatCard label={`Came in — ${shortMonth}`} value={fmt(data.monthIncome)} sub={`${data.incomeCount} payment${data.incomeCount !== 1 ? 's' : ''}`} bg="#eae1ff" ink="#54407f" subColor="#5c4a86" />
            <StatCard label={`Went out — ${shortMonth}`} value={fmt(data.monthExpense)} sub={`${data.expenseCount} expense${data.expenseCount !== 1 ? 's' : ''}`} bg="#ffe3dc" ink="#9c3a22" subColor="#a4462f" />
            <StatCard label={isDay ? 'Kept that day' : 'Kept this month'} value={(data.monthNet < 0 ? '−' : '') + fmt(Math.abs(data.monthNet))} sub={data.monthIncome > 0 ? `${data.savingsRatePct}% saved` : 'Nothing in yet'} bg="#fff1cc" ink="#7a5300" subColor="#856000" />
          </div>

          <div className="section-grid-2">
            <section className="card stack-tight">
              <div>
                <h3 className="card-h">Where it went</h3>
                <div className="sub-meta">{monthLabel} · by category</div>
              </div>
              {expSegs.length === 0
                ? <p className="muted text-sm">No expenses {isDay ? 'that day' : 'this month'}</p>
                : <DonutChart fmt={fmt} segments={expSegs} label="Spent" total={data.monthExpense} />
              }
            </section>

            <section className="card stack-tight">
              <div>
                <h3 className="card-h">Where it came from</h3>
                <div className="sub-meta">{monthLabel} · by source</div>
              </div>
              {incSegs.length === 0
                ? <p className="muted text-sm">No income {isDay ? 'that day' : 'this month'}</p>
                : <DonutChart fmt={fmt} segments={incSegs} label="Earned" total={data.monthIncome} />
              }
            </section>
          </div>

          {settings.showTrend && trend && trend.some(p => p.income || p.expense) && (
            <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div>
                <h3 className="card-h">Last 6 months</h3>
                <div className="sub-meta">Income vs expense</div>
              </div>
              <TrendChart points={trend} money={fmt} />
            </section>
          )}

          <section className="card stack-tight">
            <div>
              <h3 className="card-h">Budget check</h3>
              <div className="sub-meta">{monthLabel}</div>
            </div>
            {(data.budgets || []).length === 0 ? (
              <p className="muted text-sm">No budgets set for this month</p>
            ) : (
              <div className="stack-tight">
                {data.budgets.map((b, i) => {
                  const pct = b.limit > 0 ? Math.min((b.spent / b.limit) * 100, 100) : 0
                  const color = b.overLimit ? DANGER : colorAt(i)
                  return (
                    <div key={b.category}>
                      <div style={{ display: 'flex', alignItems: 'baseline', gap: 9, fontSize: 13, marginBottom: 6 }}>
                        <span style={{ fontWeight: 700, flex: 1, minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{b.category}</span>
                        <span className="tnum muted">{fmt(b.spent)} / {fmt(b.limit)}</span>
                        {b.overLimit && <span style={{ fontSize: 11, fontWeight: 700, color: '#9c3a22', background: '#ffe3dc', borderRadius: 999, padding: '2px 8px' }}>over</span>}
                      </div>
                      <div style={{ height: 8, background: '#f0e5d7', borderRadius: 999, overflow: 'hidden' }}>
                        <div style={{ height: 8, background: color, borderRadius: 999, width: `${pct}%`, transition: 'width 0.3s' }} />
                      </div>
                    </div>
                  )
                })}
              </div>
            )}
          </section>

          <section className="card">
            <div style={{ display: 'flex', alignItems: 'baseline', justifyContent: 'space-between', marginBottom: 14 }}>
              <div style={{ fontSize: 11, fontWeight: 700, letterSpacing: '0.1em', textTransform: 'uppercase', color: '#6f6880' }}>Debts snapshot</div>
              <Link to="/debts" style={{ fontSize: 13, fontWeight: 700 }}>View IOUs →</Link>
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 12 }}>
              {[
                { label: 'Lent out', value: fmt(data.debts?.lent), color: '#0b6b52' },
                { label: 'Borrowed', value: fmt(data.debts?.borrowed), color: '#9c3a22' },
                { label: 'Net', value: (data.debts?.net < 0 ? '−' : '') + fmt(Math.abs(data.debts?.net ?? 0)), color: (data.debts?.net ?? 0) >= 0 ? '#0b6b52' : '#9c3a22' },
              ].map(({ label, value, color }) => (
                <div key={label}>
                  <div style={{ fontSize: 11, fontWeight: 800, color: '#6f6880', letterSpacing: '0.06em', textTransform: 'uppercase', marginBottom: 4, fontFamily: '"Bricolage Grotesque"' }}>{label}</div>
                  <div className="figure" style={{ fontSize: 20, color }}>{value}</div>
                </div>
              ))}
            </div>
          </section>
        </>
      )}
    </>
  )
}
