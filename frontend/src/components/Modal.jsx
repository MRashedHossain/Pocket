import { useEffect, useId, useRef } from 'react'

const FOCUSABLE = [
  'a[href]', 'button:not([disabled])', 'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])', 'textarea:not([disabled])', '[tabindex]:not([tabindex="-1"])',
].join(',')
const FIELDS = 'input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled])'

const focusables = el => [...el.querySelectorAll(FOCUSABLE)].filter(n => !n.closest('[hidden], [inert]'))

// Body scroll lock, counted so a dialog opened over another (a confirm over an
// edit form) doesn't unlock the page when only the top one closes.
let locks = 0
let savedOverflow = ''
function lockScroll() {
  if (locks++ === 0) { savedOverflow = document.body.style.overflow; document.body.style.overflow = 'hidden' }
}
function unlockScroll() {
  if (--locks === 0) document.body.style.overflow = savedOverflow
}

// Modal is the one dialog shell every popup uses.
//   - role="dialog" (or "alertdialog"), aria-modal, labelled by its title
//   - Escape and a click on the backdrop call onClose
//   - on open, focus goes to `initialFocus`, else an already-autofocused
//     element, else the first form field, else the first focusable element
//   - Tab / Shift+Tab stay inside the dialog
//   - on close, focus returns to whatever had it before (the trigger)
//   - the page behind doesn't scroll while it's open
// `title` renders a visible heading; `label` names a dialog without one.
export default function Modal({
  id, title, label, onClose, children, role = 'dialog', describedBy,
  initialFocus, overlayClassName = 'modal-overlay', className = 'modal-box',
}) {
  const boxRef = useRef(null)
  const titleId = useId()
  const closeRef = useRef(onClose)
  closeRef.current = onClose
  // Read during the first render: by the time effects run, an autoFocus
  // field inside the dialog has already taken focus from the trigger.
  const triggerRef = useRef(undefined)
  if (triggerRef.current === undefined) triggerRef.current = document.activeElement

  useEffect(() => {
    const trigger = triggerRef.current
    lockScroll()
    const box = boxRef.current
    if (box && !box.contains(document.activeElement)) {
      const target = initialFocus?.current || box.querySelector(FIELDS) || focusables(box)[0] || box
      target.focus({ preventScroll: true })
    }
    return () => {
      unlockScroll()
      if (trigger && trigger.isConnected && typeof trigger.focus === 'function') trigger.focus({ preventScroll: true })
    }
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  const onKeyDown = e => {
    if (e.key === 'Escape') {
      e.stopPropagation()
      closeRef.current?.()
      return
    }
    if (e.key !== 'Tab') return
    const items = focusables(boxRef.current)
    if (items.length === 0) { e.preventDefault(); return }
    const first = items[0]
    const last = items[items.length - 1]
    if (e.shiftKey && (document.activeElement === first || !boxRef.current.contains(document.activeElement))) {
      e.preventDefault(); last.focus()
    } else if (!e.shiftKey && document.activeElement === last) {
      e.preventDefault(); first.focus()
    }
  }

  return (
    // Clicking the backdrop closes; keyboard users have Escape (handled above).
    // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions
    <div className={overlayClassName} onClick={() => closeRef.current?.()}>
      <div ref={boxRef} id={id} className={className} role={role} aria-modal="true" tabIndex={-1}
        aria-labelledby={title ? titleId : undefined} aria-label={title ? undefined : label}
        aria-describedby={describedBy}
        onKeyDown={onKeyDown} onClick={e => e.stopPropagation()}>
        {title && <h3 id={titleId} className="modal-title">{title}</h3>}
        {children}
      </div>
    </div>
  )
}
