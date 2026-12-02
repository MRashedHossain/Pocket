import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import api, { clearApiCache } from './client'

// Swap the transport so no network is touched; interceptors/cache still run.
function mockAdapter() {
  const calls = []
  api.defaults.adapter = async config => {
    calls.push(`${config.method} ${config.url}`)
    return { data: { n: calls.length }, status: 200, statusText: 'OK', headers: {}, config }
  }
  return calls
}

describe('api client', () => {
  beforeEach(() => { clearApiCache(); vi.useRealTimers() })

  it('serves repeat GETs from the cache', async () => {
    const calls = mockAdapter()
    const a = await api.get('/expenses')
    const b = await api.get('/expenses')
    expect(calls).toHaveLength(1)
    expect(b.cached).toBe(true)
    expect(b.data).toEqual(a.data)
  })

  it('a cached GET keeps the next-page cursor', async () => {
    api.defaults.adapter = async config =>
      ({ data: [1, 2], status: 200, statusText: 'OK', headers: { 'x-next-cursor': 'abc' }, config })
    await api.get('/debts')
    const again = await api.get('/debts')
    expect(again.cached).toBe(true)
    expect(again.headers['x-next-cursor']).toBe('abc')
  })

  it('never caches /auth/me, which re-issues the token', async () => {
    const calls = mockAdapter()
    await api.get('/auth/me')
    const again = await api.get('/auth/me')
    expect(calls).toHaveLength(2)
    expect(again.cached).toBeUndefined()
  })

  it('keys the cache by params', async () => {
    const calls = mockAdapter()
    await api.get('/expenses', { params: { month: '2026-01' } })
    await api.get('/expenses', { params: { month: '2026-02' } })
    expect(calls).toHaveLength(2)
  })

  it('clears the cache after a write', async () => {
    const calls = mockAdapter()
    await api.get('/expenses')
    await api.post('/expenses', {})
    await api.get('/expenses')
    expect(calls).toEqual(['get /expenses', 'post /expenses', 'get /expenses'])
  })

  it('expires entries after the TTL', async () => {
    const calls = mockAdapter()
    vi.useFakeTimers()
    await api.get('/expenses')
    vi.advanceTimersByTime(46000)
    await api.get('/expenses')
    expect(calls).toHaveLength(2)
  })

  it('sends the bearer token when present', async () => {
    localStorage.setItem('token', 'abc')
    let auth
    api.defaults.adapter = async config => {
      auth = config.headers.Authorization
      return { data: {}, status: 200, statusText: 'OK', headers: {}, config }
    }
    await api.get('/auth/me')
    expect(auth).toBe('Bearer abc')
  })
})

describe('401 handling', () => {
  const reject401 = config => Promise.reject(Object.assign(new Error('401'), {
    config, response: { status: 401, data: { error: { message: 'Invalid credentials' } } },
  }))
  let assign
  beforeEach(() => {
    clearApiCache()
    api.defaults.adapter = reject401
    assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, pathname: '/dashboard', assign })
  })
  afterEach(() => vi.unstubAllGlobals())

  it.each(['/auth/login', '/auth/register'])('does not redirect or clear the token for %s', async url => {
    localStorage.setItem('token', 'keep')
    await expect(api.post(url, {})).rejects.toMatchObject({ response: { status: 401 } })
    expect(assign).not.toHaveBeenCalled()
    expect(localStorage.getItem('token')).toBe('keep')
  })

  it('clears the token and redirects to /login for other 401s', async () => {
    localStorage.setItem('token', 'stale')
    await expect(api.get('/expenses')).rejects.toBeTruthy()
    expect(localStorage.getItem('token')).toBeNull()
    expect(assign).toHaveBeenCalledWith('/login')
  })

  it('signs a blocked account out to /login?blocked=1', async () => {
    api.defaults.adapter = async config => {
      const err = new Error('Forbidden')
      err.config = config
      err.response = { status: 403, data: { error: { code: 'account_blocked', message: 'blocked' } }, config }
      throw err
    }
    localStorage.setItem('token', 'blocked-user')
    await expect(api.get('/expenses')).rejects.toMatchObject({ response: { status: 403 } })
    expect(localStorage.getItem('token')).toBeNull()
    expect(assign).toHaveBeenCalledWith('/login?blocked=1')
  })

  it('leaves other 403s alone', async () => {
    api.defaults.adapter = async config => {
      const err = new Error('Forbidden')
      err.config = config
      err.response = { status: 403, data: { error: { code: 'forbidden' } }, config }
      throw err
    }
    localStorage.setItem('token', 'keep')
    await expect(api.get('/expenses')).rejects.toBeTruthy()
    expect(localStorage.getItem('token')).toBe('keep')
    expect(assign).not.toHaveBeenCalled()
  })

  it('never caches notifications or admin data', async () => {
    const calls = []
    api.defaults.adapter = async config => {
      calls.push(config.url)
      return { data: { count: calls.length }, status: 200, statusText: 'OK', headers: {}, config }
    }
    for (const url of ['/notifications/unread-count', '/notifications', '/admin/stats']) {
      await api.get(url)
      await api.get(url)
    }
    expect(calls).toHaveLength(6)
  })

  it('does not redirect when already on /login', async () => {
    vi.stubGlobal('location', { ...window.location, pathname: '/login', assign })
    await expect(api.get('/auth/me')).rejects.toBeTruthy()
    expect(assign).not.toHaveBeenCalled()
  })
})
