import { createContext, useCallback, useContext, useMemo, useRef, useState } from 'react'

const ToastContext = createContext(null)

// Small transient messages: toast.success('Saved'), toast.error('Failed'),
// optionally with one action, e.g. { action: { label: 'Undo', onClick } }.
export function ToastProvider({ children }) {
  const [toasts, setToasts] = useState([])
  const nextId = useRef(1)

  const dismiss = useCallback(id => setToasts(ts => ts.filter(t => t.id !== id)), [])

  const show = useCallback((kind, message, { action, duration } = {}) => {
    const id = nextId.current++
    setToasts(ts => [...ts.slice(-2), { id, kind, message, action }])
    setTimeout(() => dismiss(id), duration ?? (action ? 6000 : 3500))
    return id
  }, [dismiss])

  const api = useMemo(() => ({
    success: (m, o) => show('success', m, o),
    error: (m, o) => show('error', m, o),
    dismiss,
  }), [show, dismiss])

  return (
    <ToastContext.Provider value={api}>
      {children}
      <div className="toast-region" role="status" aria-live="polite">
        {toasts.map(t => (
          <div key={t.id} className={`toast toast-${t.kind}`}>
            <span>{t.message}</span>
            {t.action && (
              <button type="button" className="toast-action"
                onClick={() => { dismiss(t.id); t.action.onClick() }}>
                {t.action.label}
              </button>
            )}
            <button type="button" className="toast-close" aria-label="Dismiss" onClick={() => dismiss(t.id)}>×</button>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  )
}

const noop = { success: () => {}, error: () => {}, dismiss: () => {} }
export const useToast = () => useContext(ToastContext) || noop
