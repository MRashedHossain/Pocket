import { useLayoutEffect, useRef, useState } from 'react'
import { fmtMonth } from '../lib/format'

// Validated pair (dataviz validator, light surface): both ≥ 3:1 contrast,
// CVD ΔE 10 (protan). Identity is also carried by the legend and tooltip.
export const TREND_COLORS = { income: '#0b8f80', expense: '#e8553a' }

const H = 190, PAD_L = 40, PAD_B = 24, PAD_T = 8
const MONTH_SHORT = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
const short = ym => MONTH_SHORT[Number(ym.split('-')[1]) - 1] || ym

// "Nice" axis maximum and three gridline steps.
function niceMax(v) {
  if (v <= 0) return 100
  const mag = 10 ** Math.floor(Math.log10(v))
  for (const m of [1, 1.5, 2, 3, 4, 5, 6, 8, 10]) if (m * mag >= v) return m * mag
  return 10 * mag
}
const compact = n => n >= 1e6 ? `${+(n / 1e6).toFixed(1)}M` : n >= 1e3 ? `${+(n / 1e3).toFixed(1)}k` : String(n)

// Income vs expense per month, grouped bars on one axis.
export default function TrendChart({ points, money }) {
  const [hover, setHover] = useState(null)
  // Draw at the real pixel width so text stays 11px on every screen instead
  // of scaling with a viewBox.
  const box = useRef(null)
  const [W, setW] = useState(560)
  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    const measure = () => { if (el.clientWidth) setW(el.clientWidth) }
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  if (!points?.length) return null
  const max = niceMax(Math.max(...points.flatMap(p => [p.income, p.expense])))
  const plotW = W - PAD_L, plotH = H - PAD_B - PAD_T
  const slot = plotW / points.length
  const barW = Math.max(4, Math.min(18, (slot - 14) / 2))
  const y = v => PAD_T + plotH - (v / max) * plotH
  const grid = [0, max / 2, max]

  // A bar with 4px rounded top, square at the baseline.
  const bar = (x, v, color) => {
    const top = y(v), h = PAD_T + plotH - top
    if (h <= 0) return null
    const r = Math.min(4, h, barW / 2)
    return <path d={`M${x},${top + h} V${top + r} Q${x},${top} ${x + r},${top} H${x + barW - r} Q${x + barW},${top} ${x + barW},${top + r} V${top + h} Z`} fill={color} />
  }

  const hp = hover != null ? points[hover] : null

  return (
    <div className="trend-chart">
      <div className="trend-legend" aria-hidden="true">
        <span><i style={{ background: TREND_COLORS.income }} />Income</span>
        <span><i style={{ background: TREND_COLORS.expense }} />Expense</span>
      </div>
      <div ref={box} style={{ position: 'relative' }}>
        <svg width={W} height={H} viewBox={`0 0 ${W} ${H}`} style={{ display: 'block', maxWidth: '100%' }} aria-hidden="true">
          {grid.map(g => (
            <g key={g}>
              <line x1={PAD_L} x2={W} y1={y(g)} y2={y(g)} stroke={g === 0 ? '#ded0bd' : '#f0e5d7'} strokeWidth="1" />
              <text x={PAD_L - 8} y={y(g) + 4} textAnchor="end" fontSize="11" fill="#6f6880">{compact(g)}</text>
            </g>
          ))}
          {points.map((p, i) => {
            const cx = PAD_L + slot * i + slot / 2
            return (
              <g key={p.month}>
                {hover === i && <rect x={PAD_L + slot * i + 2} y={PAD_T} width={slot - 4} height={plotH} fill="#f6efe5" rx="6" />}
                {bar(cx - barW - 1, p.income, TREND_COLORS.income)}
                {bar(cx + 1, p.expense, TREND_COLORS.expense)}
                <text x={cx} y={H - 6} textAnchor="middle" fontSize="11.5" fill="#6f6880" fontWeight={hover === i ? 700 : 500}>{short(p.month)}</text>
                {/* hit target: the whole month slot */}
                <rect x={PAD_L + slot * i} y={0} width={slot} height={H} fill="transparent"
                  onMouseEnter={() => setHover(i)} onMouseLeave={() => setHover(null)}
                  onClick={() => setHover(h => h === i ? null : i)} />
              </g>
            )
          })}
        </svg>
        {hp && (
          <div className="trend-tip" role="presentation"
            style={{ left: `${Math.min(80, Math.max(20, ((PAD_L + slot * hover + slot / 2) / W) * 100))}%` }}>
            <strong>{fmtMonth(hp.month)}</strong>
            <span><i style={{ background: TREND_COLORS.income }} />Income <b className="tnum">{money(hp.income)}</b></span>
            <span><i style={{ background: TREND_COLORS.expense }} />Expense <b className="tnum">{money(hp.expense)}</b></span>
            <span className="trend-tip-net">Kept <b className="tnum">{money(hp.income - hp.expense)}</b></span>
          </div>
        )}
      </div>
      <table className="sr-only">
        <caption>Income and expense, last {points.length} months</caption>
        <thead><tr><th>Month</th><th>Income</th><th>Expense</th></tr></thead>
        <tbody>{points.map(p => <tr key={p.month}><td>{fmtMonth(p.month)}</td><td>{money(p.income)}</td><td>{money(p.expense)}</td></tr>)}</tbody>
      </table>
    </div>
  )
}
