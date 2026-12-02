import { describe, it, expect, afterEach, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import EntryModal from './EntryModal'
import PeriodPicker, { usePeriod } from './PeriodPicker'

afterEach(() => vi.useRealTimers())

// Only Date is faked so React and promises keep running normally.
const at = (...args) => { vi.useFakeTimers({ toFake: ['Date'] }); vi.setSystemTime(new Date(...args)) }

describe('local "today" defaults (TZ=Asia/Dhaka)', () => {
  it('new expense defaults to the local date just after midnight', () => {
    at(2026, 11, 2, 3, 0) // 03:00 local, still 1 Dec in UTC
    render(<EntryModal kind="expense" cats={[]} onClose={() => {}} />)
    expect(screen.getByText('2 December 2026')).toBeInTheDocument()
  })

  it('period picker opens on the local month on the 1st before 6 AM', () => {
    at(2026, 11, 1, 1, 0) // 1 Dec 01:00 local = 30 Nov in UTC
    function Harness() { const p = usePeriod(); return <><PeriodPicker period={p} /><span>{p.label}</span></> }
    render(<Harness />)
    expect(screen.getByText('December 2026')).toBeInTheDocument()
  })
})
