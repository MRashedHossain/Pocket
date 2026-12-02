import { describe, it, expect, vi, afterEach } from 'vitest'
import { act, renderHook } from '@testing-library/react'
import { absoluteUrl, listPath, useDebounced } from './AdminUsers'

describe('admin user list helpers', () => {
  afterEach(() => vi.useRealTimers())

  it('sends a search only from 2 characters, trimmed', () => {
    expect(listPath('active', '')).toBe('/admin/users?status=active')
    expect(listPath('all', ' r ')).toBe('/admin/users?status=all')
    expect(listPath('blocked', ' ra% ')).toBe('/admin/users?status=blocked&q=ra%25')
  })

  it('makes a reset path absolute with this origin, and keeps absolute URLs', () => {
    expect(absoluteUrl('/reset-password/abc')).toBe(`${window.location.origin}/reset-password/abc`)
    expect(absoluteUrl('https://pocket.example.com/reset-password/abc')).toBe('https://pocket.example.com/reset-password/abc')
  })

  it('debounces the search by 300 ms', () => {
    vi.useFakeTimers()
    const { result, rerender } = renderHook(({ v }) => useDebounced(v), { initialProps: { v: '' } })
    rerender({ v: 'ra' })
    rerender({ v: 'rah' })
    act(() => vi.advanceTimersByTime(299))
    expect(result.current).toBe('')
    act(() => vi.advanceTimersByTime(1))
    expect(result.current).toBe('rah')
  })
})
