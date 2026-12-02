import { describe, it, expect } from 'vitest'
import { fmtMoney, fmtDate, fmtMonth, errMsg } from './format'

describe('format', () => {
  it('formats money with the symbol and grouping', () => {
    expect(fmtMoney(1250)).toBe('৳1,250')
    expect(fmtMoney(1250, '$')).toBe('$1,250')
    expect(fmtMoney(-300, 'Tk ')).toBe('−Tk 300')
    expect(fmtMoney(0)).toBe('৳0')
    expect(fmtMoney(undefined)).toBe('৳0')
    expect(fmtMoney(99.6)).toBe('৳100')
  })
  it('formats dates and months', () => {
    expect(fmtDate('2026-08-03')).toBe('3 August 2026')
    expect(fmtDate('')).toBe('')
    expect(fmtMonth('2026-12')).toBe('December 2026')
  })
  it('extracts server error messages', () => {
    expect(errMsg({ response: { data: { error: { message: 'Nope' } } } }, 'x')).toBe('Nope')
    expect(errMsg(new Error('net'), 'Fallback')).toBe('Fallback')
  })
})
