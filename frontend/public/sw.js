/* Pocket service worker — app-shell cache so the PWA launches offline. */
const CACHE = 'pocket-v5'
const SHELL = ['/', '/index.html', '/manifest.json']

self.addEventListener('install', (e) => {
  e.waitUntil(
    caches.open(CACHE)
      .then((c) => Promise.allSettled(SHELL.map((url) => c.add(url))))
      .then(() => self.skipWaiting())
  )
})

self.addEventListener('activate', (e) => {
  e.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim())
  )
})

self.addEventListener('fetch', (e) => {
  const { request } = e
  if (request.method !== 'GET') return

  const url = new URL(request.url)
  if (url.pathname.startsWith('/api/')) return // never cache API traffic

  const sameOrigin = url.origin === self.location.origin
  // Icons / images change between releases — always try the network first so a
  // new logo shows up on the next reload, falling back to cache only offline.
  const isImage = /\.(png|ico|svg|jpg|jpeg|webp|gif)$/i.test(url.pathname)

  if (request.mode === 'navigate' || (sameOrigin && isImage)) {
    e.respondWith(
      fetch(request)
        .then((res) => {
          if (res.ok && sameOrigin) {
            const copy = res.clone()
            const key = request.mode === 'navigate' ? '/index.html' : request
            caches.open(CACHE).then((c) => c.put(key, copy))
          }
          return res
        })
        .catch(() =>
          caches.match(request.mode === 'navigate' ? '/index.html' : request)
        )
    )
    return
  }

  // Hashed JS/CSS and other static assets: cache first, then network.
  e.respondWith(
    caches.match(request).then(
      (hit) =>
        hit ||
        fetch(request).then((res) => {
          if (res.ok && sameOrigin) {
            const copy = res.clone()
            caches.open(CACHE).then((c) => c.put(request, copy))
          }
          return res
        })
    )
  )
})

// ── Web Push ──────────────────────────────────────────────────────────────
// The server sends {id, title, body, link}. Shown as a system notification;
// a click focuses an open Pocket tab (or opens one) at the link.
self.addEventListener('push', (e) => {
  let data = {}
  try { data = e.data ? e.data.json() : {} } catch { data = { body: e.data && e.data.text() } }
  const title = data.title || 'Pocket'
  e.waitUntil(
    self.registration.showNotification(title, {
      body: data.body || '',
      icon: '/pwa-192.png',
      badge: '/pwa-192.png',
      tag: data.id || undefined,
      data: { link: typeof data.link === 'string' && data.link.startsWith('/') && !data.link.startsWith('//') ? data.link : '/dashboard' },
    })
  )
})

self.addEventListener('notificationclick', (e) => {
  e.notification.close()
  const url = new URL(e.notification.data?.link || '/dashboard', self.location.origin).href
  e.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((tabs) => {
      const tab = tabs.find((t) => new URL(t.url).origin === self.location.origin)
      if (tab) return tab.focus().then((t) => (t && 'navigate' in t ? t.navigate(url) : t))
      return self.clients.openWindow(url)
    })
  )
})
