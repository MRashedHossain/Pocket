import { useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { useAuth } from '../contexts/AuthContext'

export default function Login() {
  const { login } = useAuth()
  const navigate = useNavigate()
  const [form, setForm] = useState({ email: '', password: '' })
  const [params] = useSearchParams()
  // Set when the app was signed out because an admin blocked the account.
  const [error, setError] = useState(params.get('blocked') ? 'This account has been blocked. Contact support.' : '')
  const [busy, setBusy] = useState(false)

  const submit = async e => {
    e.preventDefault()
    if (busy) return
    setError('')
    setBusy(true)
    try {
      await login(form.email, form.password)
      navigate('/dashboard')
    } catch (err) {
      setError(err.response?.data?.error?.message || 'Login failed')
      setBusy(false)
    }
  }

  return (
    <div className="auth-shell">
      <div className="login-mobile-header">
        <img src="/favicon.png" alt="Pocket" width="32" height="32" className="logo-img logo-img-sm" />
        <span className="wordmark wordmark-sm">Pocket</span>
        <h1 className="sr-only">Pocket — money, minus the mystery.</h1>
      </div>
      <div className="auth-body">
      <div className="login-art auth-hero-panel">
        <div className="row-center-10">
          <img src="/favicon.png" alt="Pocket" width="34" height="34" className="logo-img" />
          <span className="wordmark">Pocket</span>
        </div>
        <div>
          <h1 className="hero-title">Money, minus the mystery.</h1>
          <p className="hero-lead">
            Track what you spend, what comes in, the pots you share with friends, and who still owes who.
          </p>
          <div className="row-wrap-10">
            <span className="badge badge-green">Budgets that nudge</span>
            <span className="badge badge-amber">Shared pots</span>
            <span className="badge badge-coral">IOU tracker</span>
          </div>
        </div>
        <div className="hero-note">Track every taka · stay in control</div>
      </div>

      <div className="auth-main">
        <form onSubmit={submit} className="auth-card">
          <div>
            <h2 className="auth-title">Welcome back</h2>
            <p className="auth-sub">Let’s see where your money went this month.</p>
          </div>

          <div>
            <label className="lbl" htmlFor="email">Email</label>
            <input className="inp" id="email" type="email" autoComplete="username" required
              value={form.email} onChange={e => setForm(f => ({ ...f, email: e.target.value }))} />
          </div>
          <div>
            <label className="lbl" htmlFor="password">Password</label>
            <input className="inp" id="password" type="password" autoComplete="current-password" required
              value={form.password} onChange={e => setForm(f => ({ ...f, password: e.target.value }))} />
          </div>

          {error && (
            <div className="form-error">{error}</div>
          )}

          <button type="submit" className="btn-coral w-full" disabled={busy}>
            {busy ? 'Signing in…' : 'Let me in'}
          </button>

          <p className="auth-foot">
            No account?{' '}
            <Link to="/register" className="link-violet">Create one</Link>
          </p>
        </form>
      </div>
      </div>
    </div>
  )
}
