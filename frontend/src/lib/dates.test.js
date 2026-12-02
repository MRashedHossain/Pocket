import { describe, it, expect, afterEach, vi } from 'vitest'
import { todayISO, thisMonthISO } from './dates'

// vite.config.js pins TZ=Asia/Dhaka (UTC+6) for the test run, the timezone where
// toISOString() and the local calendar date disagree from 00:00 to 05:59.
describe('local calendar dates', () => {
  afterEach(() => vi.useRealTimers())

  it('runs in Asia/Dhaka', () => {
    expect(new Date(2026, 0, 1).getTimezoneOffset()).toBe(-360)
  })

  it('todayISO is the local date just after midnight', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 11, 2, 3, 0)) // 2 Dec 03:00 local = 1 Dec 21:00 UTC
    expect(new Date().toISOString().slice(0, 10)).toBe('2026-12-01') // the old, wrong answer
    expect(todayISO()).toBe('2026-12-02')
  })

  it('thisMonthISO is the local month on the 1st before 6 AM', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 11, 1, 1, 0)) // 1 Dec 01:00 local = 30 Nov 19:00 UTC
    expect(thisMonthISO()).toBe('2026-12')
  })

  it('pads single-digit months and days', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 0, 5, 12, 0))
    expect(todayISO()).toBe('2026-01-05')
    expect(thisMonthISO()).toBe('2026-01')
  })

  it('late evening stays on the same local day', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 11, 31, 23, 59))
    expect(todayISO()).toBe('2026-12-31')
  })
})
