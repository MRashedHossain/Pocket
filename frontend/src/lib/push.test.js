import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'

vi.mock('../api/client', () => ({
  default: { get: vi.fn(), post: vi.fn(), delete: vi.fn() },
}))
import api from '../api/client'
import { pushState, enablePush, disablePush, currentEndpoint, keyBytes, pushSupport } from './push'

// A fake browser: Notification, PushManager and a service worker
// registration whose subscription can be toggled.
function fakeBrowser({ permission = 'default', grant = 'granted', subscribed = false } = {}) {
  let sub = subscribed ? fakeSub() : null
  function fakeSub() {
    return {
      endpoint: 'https://push.example/dev1',
      toJSON: () => ({ endpoint: 'https://push.example/dev1', keys: { p256dh: 'P', auth: 'A' } }),
      unsubscribe: vi.fn(async () => { sub = null; return true }),
    }
  }
  const reg = {
    pushManager: {
      getSubscription: vi.fn(async () => sub),
      subscribe: vi.fn(async () => { sub = fakeSub(); return sub }),
    },
  }
  const Notification = { permission, requestPermission: vi.fn(async () => { Notification.permission = grant; return grant }) }
  vi.stubGlobal('Notification', Notification)
  vi.stubGlobal('PushManager', function PushManager() {})
  Object.defineProperty(navigator, 'serviceWorker', {
    configurable: true,
    value: { getRegistration: vi.fn(async () => reg), register: vi.fn(async () => reg), ready: Promise.resolve(reg) },
  })
  return { reg, Notification, current: () => sub }
}

describe('push.js', () => {
  beforeEach(() => {
    api.get.mockResolvedValue({ data: { enabled: true, key: 'BEl62iUYgUivxIkv69yViEuiBIa-Ib9-SkvMeAtA3LFgDzkrxZJjSgSnfckjBJuBkr3qBUYIHBQFLXYp5Nksh8U' } })
    api.post.mockResolvedValue({})
    api.delete.mockResolvedValue({})
  })
  afterEach(() => {
    vi.unstubAllGlobals()
    delete navigator.serviceWorker
    vi.clearAllMocks()
  })

  it('reports an unsupported browser without asking anything', async () => {
    delete navigator.serviceWorker
    expect(pushSupport()).toBe('unsupported')
    expect(await pushState()).toBe('unsupported')
    expect(api.get).not.toHaveBeenCalled()
  })

  it('reports a server without VAPID keys as disabled', async () => {
    fakeBrowser()
    api.get.mockResolvedValue({ data: { enabled: false, key: '' } })
    expect(await pushState()).toBe('disabled')
  })

  it('reports denied, off and on', async () => {
    fakeBrowser({ permission: 'denied' })
    expect(await pushState()).toBe('denied')
    fakeBrowser()
    expect(await pushState()).toBe('off')
    fakeBrowser({ permission: 'granted', subscribed: true })
    expect(await pushState()).toBe('on')
  })

  it('does not subscribe when the user says no', async () => {
    const b = fakeBrowser({ grant: 'denied' })
    expect(await enablePush()).toBe('denied')
    expect(b.reg.pushManager.subscribe).not.toHaveBeenCalled()
    expect(api.post).not.toHaveBeenCalled()
  })

  it('subscribes with the VAPID key and posts the subscription when granted', async () => {
    const b = fakeBrowser()
    expect(await enablePush()).toBe('on')
    expect(b.Notification.requestPermission).toHaveBeenCalledTimes(1)
    const opts = b.reg.pushManager.subscribe.mock.calls[0][0]
    expect(opts.userVisibleOnly).toBe(true)
    expect(opts.applicationServerKey).toBeInstanceOf(Uint8Array)
    expect(opts.applicationServerKey.length).toBe(65)
    expect(api.post).toHaveBeenCalledWith('/push/subscriptions', { endpoint: 'https://push.example/dev1', keys: { p256dh: 'P', auth: 'A' } })
  })

  it('unsubscribes and tells the server', async () => {
    const b = fakeBrowser({ permission: 'granted', subscribed: true })
    expect(await currentEndpoint()).toBe('https://push.example/dev1')
    expect(await disablePush()).toBe('off')
    expect(b.current()).toBe(null)
    expect(api.delete).toHaveBeenCalledWith('/push/subscriptions', { data: { endpoint: 'https://push.example/dev1' } })
    expect(await currentEndpoint()).toBe(null)
  })

  it('decodes base64url keys', () => {
    expect([...keyBytes('AQID_-8')]).toEqual([1, 2, 3, 255, 239])
  })
})
