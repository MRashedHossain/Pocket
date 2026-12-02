import { createContext, useContext, useState, useEffect } from 'react'
import api from '../api/client'
import { currentEndpoint, unsubscribeLocally } from '../lib/push'

const AuthContext = createContext(null)

export function AuthProvider({ children }) {
  const [user, setUser] = useState(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    const token = localStorage.getItem('token')
    if (!token) { setLoading(false); return }
    // /auth/me also hands back a fresh token (tokens last a day), so opening
    // the app keeps the session going.
    api.get('/auth/me')
      .then(res => {
        const { token: fresh, ...me } = res.data
        if (fresh) localStorage.setItem('token', fresh)
        setUser(me)
      })
      // Only a 401 means the session is over (logged out elsewhere, password
      // changed, account deleted). A network blip or a 500 keeps the token so
      // a reload can recover.
      .catch(err => { if (err.response?.status === 401) localStorage.removeItem('token') })
      .finally(() => setLoading(false))
  }, [])

  const login = async (email, password) => {
    const res = await api.post('/auth/login', { email, password })
    localStorage.setItem('token', res.data.token)
    setUser(res.data.user)
    return res.data.user
  }

  const register = async (name, email, password) => {
    const res = await api.post('/auth/register', { name, email, password })
    localStorage.setItem('token', res.data.token)
    setUser(res.data.user)
    return res.data.user
  }

  const logout = async () => {
    // Tell the server which device is leaving so it stops pushing to it.
    const endpoint = await currentEndpoint()
    try { await api.post('/auth/logout', endpoint ? { endpoint } : undefined) } catch { /* signed out locally either way */ }
    if (endpoint) await unsubscribeLocally()
    localStorage.removeItem('token')
    setUser(null)
  }

  return (
    <AuthContext.Provider value={{ user, loading, login, register, logout }}>
      {children}
    </AuthContext.Provider>
  )
}

export const useAuth = () => useContext(AuthContext)
