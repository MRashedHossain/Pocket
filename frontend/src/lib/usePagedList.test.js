import { describe, it, expect, beforeEach, vi } from 'vitest'
import { renderHook, act, waitFor } from '@testing-library/react'
import api, { clearApiCache } from '../api/client'
import { usePagedList } from './usePagedList'

const page = (ids, next) => ({ data: ids.map(id => ({ id })), headers: next ? { 'x-next-cursor': next } : {} })

describe('usePagedList', () => {
  beforeEach(() => { vi.restoreAllMocks(); clearApiCache() })

  it('loads the first page, then appends the next on loadMore until no cursor', async () => {
    const get = vi.spyOn(api, 'get').mockImplementation(url => Promise.resolve(
      url === '/debts' ? page([1, 2], 'c1')
        : url === '/debts?cursor=c1' ? page([3, 4], 'c2')
          : url === '/debts?cursor=c2' ? page([5]) : page([])))
    const { result } = renderHook(() => usePagedList('/debts'))
    await act(() => result.current.load())
    expect(result.current.items.map(x => x.id)).toEqual([1, 2])
    expect(result.current.hasMore).toBe(true)

    await act(() => result.current.loadMore())
    await act(() => result.current.loadMore())
    expect(result.current.items.map(x => x.id)).toEqual([1, 2, 3, 4, 5])
    expect(result.current.hasMore).toBe(false)
    expect(get.mock.calls.map(c => c[0])).toEqual(['/debts', '/debts?cursor=c1', '/debts?cursor=c2'])
  })

  it('a reload after loading more keeps as many rows as are on screen', async () => {
    const get = vi.spyOn(api, 'get').mockImplementation(url => {
      if (url === '/projects') return Promise.resolve(page(Array.from({ length: 50 }, (_, i) => i), 'c1'))
      if (url === '/projects?cursor=c1') return Promise.resolve(page([50, 51, 52]))
      return Promise.resolve(page(Array.from({ length: 53 }, (_, i) => i)))
    })
    const { result } = renderHook(() => usePagedList('/projects'))
    await act(() => result.current.load())
    await act(() => result.current.loadMore())
    await act(() => result.current.load())
    expect(get.mock.calls.at(-1)[0]).toBe('/projects?limit=53')
    expect(result.current.items).toHaveLength(53)
  })

  it('reports a failed load', async () => {
    vi.spyOn(api, 'get').mockRejectedValue(new Error('down'))
    const { result } = renderHook(() => usePagedList('/debts'))
    await act(() => result.current.load())
    await waitFor(() => expect(result.current.loadError).toBe(true))
  })
})
