import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import api from '../api/client'
import { useToast } from '../components/Toast'

// /reset-password/:token: the one-time link an admin made for this user.
// Works signed out. A good password change ends every session and goes to
// the sign-in screen.
export default function ResetPassword() {
  const { token } = useParams()
  const navigate = useNavigate()
  const toast = useToast()
  const [check, setCheck] = useState(null) // null while loading, then { valid, email }
  const [form, setForm] = useState({ password: '', confirm: '' })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api.get(`/auth/reset-password/${encodeURIComponent(token)}`)
      .then(r => setCheck(r.data))
      .catch(() => setCheck({ valid: false, failed: true }))
  }, [token])

  const submit = async e => {
    e.preventDefault()
    if (busy) return
    if (form.password.length < 6) { setError('Use at least 6 characters.'); return }
    if (form.password !== form.confirm) { setError('The two passwords don’t match.'); return }
    setError('')
    setBusy(true)
    try {
      await api.post('/auth/reset-password', { token, password: form.password })
      localStorage.removeItem('token') // every session just ended
      toast.success('Password changed. Sign in with the new one')
      navigate('/login', { replace: true })
    } catch (err) {
      const code = err.response?.data?.error?.code
      if (code === 'invalid_token') setCheck({ valid: false })
      else setError(err.response?.data?.error?.message || 'Could not change the password. Try again.')
      setBusy(false)
    }
  }

  return (
    <div className="auth-shell">
      <main className="auth-main reset-main">
        <div className="auth-card">
          <div className="row-center-10">
            <img src="/favicon.png" alt="" width="32" height="32" className="logo-img logo-img-sm" />
            <span className="wordmark wordmark-sm">Pocket</span>
          </div>
          {check === null ? (
            <p className="muted" role="status">Checking your link…</p>
          ) : check.valid ? (
            <form onSubmit={submit} className="stack" noValidate>
              <div>
                <h1 className="auth-title">Choose a new password</h1>
                <p className="auth-sub">For {check.email}. You’ll be signed out everywhere else.</p>
              </div>
              <div>
                <label className="lbl" htmlFor="new-password">New password</label>
                <input className="inp" id="new-password" type="password" autoComplete="new-password" minLength={6} required
                  value={form.password} onChange={e => setForm(f => ({ ...f, password: e.target.value }))} />
              </div>
              <div>
                <label className="lbl" htmlFor="confirm-password">Type it again</label>
                <input className="inp" id="confirm-password" type="password" autoComplete="new-password" minLength={6} required
                  value={form.confirm} onChange={e => setForm(f => ({ ...f, confirm: e.target.value }))} />
              </div>
              {error && <div className="form-error" role="alert">{error}</div>}
              <button type="submit" className="btn-coral w-full" disabled={busy}>
                {busy ? 'Saving…' : 'Save new password'}
              </button>
            </form>
          ) : (
            <div className="stack" role="alert">
              <h1 className="auth-title">This link doesn’t work</h1>
              <p className="auth-sub">
                {check.failed
                  ? 'We couldn’t check it just now. Check your connection and reload.'
                  : 'It was already used, replaced by a newer one, or it expired. Ask whoever sent it for a new link.'}
              </p>
              <Link to="/login" className="link-violet">Go to sign in</Link>
            </div>
          )}
        </div>
      </main>
    </div>
  )
}
