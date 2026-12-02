import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { requestAddExpensePopup } from '../landing'
import { useAuth } from '../contexts/AuthContext'

export default function Register() {
  const { register } = useAuth()
  const navigate = useNavigate()
  const [form, setForm] = useState({ name: '', email: '', password: '' })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const submit = async e => {
    e.preventDefault()
    if (busy) return
    setError('')
    setBusy(true)
    try {
      await register(form.name, form.email, form.password)
      requestAddExpensePopup()
      navigate('/dashboard')
    } catch (err) {
      setError(err.response?.data?.error?.message || 'Registration failed')
      setBusy(false)
    }
  }

  return (
    <div className="auth-shell">
      <div className="login-mobile-header">
        <img src="/favicon.png" alt="Pocket" width="32" height="32" className="logo-img logo-img-sm" />
        <span className="wordmark wordmark-sm">Pocket</span>
        <h1 className="sr-only">Pocket — your money, your rules.</h1>
      </div>
      <div className="auth-body">
      <div className="login-art auth-hero-panel">
        <div className="row-center-10">
          <img src="/favicon.png" alt="Pocket" width="34" height="34" className="logo-img" />
          <span className="wordmark">Pocket</span>
        </div>
        <div>
          <h1 className="hero-title">Your money, your rules.</h1>
          <p className="hero-lead">
            Start tracking in seconds. No spreadsheets, no clutter — just a clear picture of your finances.
          </p>
          <div className="row-wrap-10">
            <span className="badge badge-green">Free forever</span>
            <span className="badge badge-amber">No ads</span>
            <span className="badge badge-coral">Private</span>
          </div>
        </div>
        <div className="hero-note">Track every taka · stay in control</div>
      </div>

      <div className="auth-main">
        <form onSubmit={submit} className="auth-card">
          <div>
            <h2 className="auth-title">Create account</h2>
            <p className="auth-sub">Takes about 20 seconds.</p>
          </div>

          <div>
            <label className="lbl" htmlFor="name">Full name</label>
            <input className="inp" id="name" type="text" required placeholder="Nayeem Hasan"
              value={form.name} onChange={e => setForm(f => ({ ...f, name: e.target.value }))} />
          </div>
          <div>
            <label className="lbl" htmlFor="email">Email</label>
            <input className="inp" id="email" type="email" autoComplete="username" required
              value={form.email} onChange={e => setForm(f => ({ ...f, email: e.target.value }))} />
          </div>
          <div>
            <label className="lbl" htmlFor="password">Password</label>
            <input className="inp" id="password" type="password" autoComplete="new-password" required placeholder="Min 6 characters"
              value={form.password} onChange={e => setForm(f => ({ ...f, password: e.target.value }))} />
          </div>

          {error && (
            <div className="form-error">{error}</div>
          )}

          <button type="submit" className="btn-coral w-full" disabled={busy}>
            {busy ? 'Creating account…' : 'Create my account'}
          </button>

          <p className="auth-foot">
            Have an account?{' '}
            <Link to="/login" className="link-violet">Sign in</Link>
          </p>
        </form>
      </div>
      </div>
    </div>
  )
}
