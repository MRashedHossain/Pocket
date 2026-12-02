import axios from 'axios'

const api = axios.create({ baseURL: '/api/v1' })

api.interceptors.request.use(config => {
  const token = localStorage.getItem('token')
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

// A 401 from these endpoints means "wrong credentials", not "session expired":
// let the form show the server's message instead of bouncing to /login.
const AUTH_FORM_ENDPOINTS = ['/auth/login', '/auth/register']

api.interceptors.response.use(
  res => res,
  err => {
    const url = err.config?.url || ''
    const isAuthForm = AUTH_FORM_ENDPOINTS.some(p => url.startsWith(p))
    if (err.response?.status === 401 && !isAuthForm) {
      localStorage.removeItem('token')
      if (window.location.pathname !== '/login') window.location.assign('/login')
    }
    // A blocked account (403 account_blocked) is signed out and told why on
    // the sign-in screen. Sign-in itself shows the server's message inline.
    if (err.response?.status === 403 && err.response?.data?.error?.code === 'account_blocked' && !isAuthForm) {
      localStorage.removeItem('token')
      if (window.location.pathname !== '/login') window.location.assign('/login?blocked=1')
    }
    return Promise.reject(err)
  }
)

// ── In-memory GET cache ──────────────────────────────────────────────────────
// Section data barely changes between navigations, so hold successful GET
// responses briefly and serve repeat views from memory instead of re-hitting
// the network. Any write (POST/PATCH/PUT/DELETE) clears the whole cache, and
// entries expire after TTL_MS regardless.
//
// Two cache layers, on purpose (decided in plan.md Phase 7):
//   - this one makes moving between pages instant (no request at all);
//   - the server's per-user response cache (CACHE_TTL_SECONDS, default 30 s)
//     keeps repeat reads off the database.
// Your own writes clear both, so you always see your own changes at once.
// A change made somewhere else (another device or tab, or another member of a
// shared project) can take up to TTL_MS + the server TTL to show: 75 s with
// the defaults. A reload skips this layer.
//
// Never cached: /auth/me hands out a fresh token on every call, and
// notifications and admin data change through other people's actions, which
// never clear this cache.
const TTL_MS = 45000
const UNCACHED = ['/auth/', '/notifications', '/admin/']
const cache = new Map() // url -> { at, data, headers }

function cacheKey(url, config) {
  const params = config?.params
  if (!params) return url
  const qs = new URLSearchParams(params).toString()
  return qs ? `${url}?${qs}` : url
}

export function clearApiCache() {
  cache.clear()
}

const rawGet = api.get.bind(api)

api.get = (url, config) => {
  if (UNCACHED.some(p => url.startsWith(p))) return rawGet(url, config)
  const key = cacheKey(url, config)
  const hit = cache.get(key)
  if (hit && Date.now() - hit.at < TTL_MS) {
    return Promise.resolve({ data: hit.data, headers: hit.headers, cached: true })
  }
  return rawGet(url, config).then(res => {
    // headers too: paginated lists carry their next cursor in X-Next-Cursor
    cache.set(key, { at: Date.now(), data: res.data, headers: { 'x-next-cursor': res.headers?.['x-next-cursor'] } })
    return res
  })
}

for (const method of ['post', 'put', 'patch', 'delete']) {
  const raw = api[method].bind(api)
  api[method] = (...args) => raw(...args).then(res => { clearApiCache(); return res })
}

export default api
