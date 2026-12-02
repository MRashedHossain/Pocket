import { createContext, useCallback, useContext, useRef, useState } from 'react'
import Modal from './Modal'

const ConfirmContext = createContext(null)

// const confirm = useConfirm()
// if (await confirm({ title: 'Delete expense?', confirmLabel: 'Delete', danger: true })) …
// Replaces window.confirm, which blocks the page and can't be styled.
export function ConfirmProvider({ children }) {
  const [req, setReq] = useState(null)
  const confirmBtn = useRef(null)

  const confirm = useCallback(opts => new Promise(resolve => setReq({ ...opts, resolve })), [])
  const close = answer => { req?.resolve(answer); setReq(null) }

  return (
    <ConfirmContext.Provider value={confirm}>
      {children}
      {req && (
        <Modal title={req.title} role="alertdialog" onClose={() => close(false)} initialFocus={confirmBtn}
          className="modal-box confirm-box" describedBy={req.message ? 'confirm-message' : undefined}>
          {req.message && <p id="confirm-message" className="muted-15">{req.message}</p>}
          <div className="modal-actions">
            <button type="button" className="btn-ghost" onClick={() => close(false)}>{req.cancelLabel || 'Cancel'}</button>
            <button type="button" ref={confirmBtn} className={req.danger ? 'btn-danger' : 'btn-violet'}
              onClick={() => close(true)}>{req.confirmLabel || 'OK'}</button>
          </div>
        </Modal>
      )}
    </ConfirmContext.Provider>
  )
}

export const useConfirm = () => useContext(ConfirmContext) || (async () => true)
