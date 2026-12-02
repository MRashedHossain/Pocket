import api from '../api/client'

// Web Push on this device. The browser is asked for permission only from
// enablePush(), which runs on a click; nothing here prompts on page load.
//
// States:
//   unsupported  the browser has no Push API
//   ios-install  iPhone / iPad Safari: push works only in the installed app
//   disabled     the server has no VAPID keys (in-app notifications only)
//   denied       the user blocked notifications for this site
//   off / on     not subscribed / subscribed on this device

const isIOS = () => /iPad|iPhone|iPod/.test(navigator.userAgent) ||
  (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)
const isStandalone = () => window.matchMedia?.('(display-mode: standalone)').matches || navigator.standalone === true

export function pushSupport() {
  const api = 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window
  if (api) return 'ok'
  return isIOS() && !isStandalone() ? 'ios-install' : 'unsupported'
}

// applicationServerKey wants the VAPID key as bytes, not base64url.
export function keyBytes(base64url) {
  const pad = '='.repeat((4 - (base64url.length % 4)) % 4)
  const raw = atob((base64url + pad).replace(/-/g, '+').replace(/_/g, '/'))
  return Uint8Array.from(raw, c => c.charCodeAt(0))
}

async function subscription() {
  const reg = await navigator.serviceWorker.getRegistration()
  return reg ? reg.pushManager.getSubscription() : null
}

export async function pushState() {
  const support = pushSupport()
  if (support !== 'ok') return support
  const { data } = await api.get('/push/public-key')
  if (!data.enabled) return 'disabled'
  if (Notification.permission === 'denied') return 'denied'
  return (await subscription()) ? 'on' : 'off'
}

// enablePush asks for permission, subscribes and tells the server. It
// returns the new state.
export async function enablePush() {
  if (pushSupport() !== 'ok') return pushSupport()
  const permission = await Notification.requestPermission()
  if (permission !== 'granted') return permission === 'denied' ? 'denied' : 'off'
  const { data } = await api.get('/push/public-key')
  if (!data.enabled) return 'disabled'
  const reg = (await navigator.serviceWorker.getRegistration()) || (await navigator.serviceWorker.register('/sw.js'))
  await navigator.serviceWorker.ready
  const sub = (await reg.pushManager.getSubscription()) ||
    (await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(data.key) }))
  const { endpoint, keys } = sub.toJSON()
  await api.post('/push/subscriptions', { endpoint, keys })
  return 'on'
}

export async function disablePush() {
  const sub = await subscription()
  if (sub) {
    const { endpoint } = sub
    await sub.unsubscribe()
    await api.delete('/push/subscriptions', { data: { endpoint } }).catch(() => {})
  }
  return 'off'
}

// currentEndpoint is this device's push endpoint, for sign-out; null when
// there is none. Never throws, and gives up after a second.
export async function currentEndpoint() {
  if (pushSupport() !== 'ok') return null
  try {
    const sub = await Promise.race([subscription(), new Promise(resolve => setTimeout(() => resolve(null), 1000))])
    return sub?.endpoint || null
  } catch {
    return null
  }
}

// unsubscribeLocally unsubscribes this browser locally (after sign-out).
export async function unsubscribeLocally() {
  try { await (await subscription())?.unsubscribe() } catch { /* nothing to undo */ }
}
