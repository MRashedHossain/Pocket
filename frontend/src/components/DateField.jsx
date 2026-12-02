import { useRef } from 'react'
import { fmtDate } from '../lib/format'

// A real <input type="date"> (so iOS/Android show their native date picker and
// the browser handles `required` validation) laid transparently over a display
// layer that reads "23 August 2026". The native input's own text renders in the
// OS locale — usually MM/DD/YYYY — so we hide it and show our own formatting.
//
// On desktop, clicking the body of a date input doesn't open the calendar (only
// the little indicator does), so we call showPicker() on click.

export default function DateField({
  value, onChange, required, id, label = 'Date',
  className = '', style, placeholder = 'Select date',
}) {
  const ref = useRef(null)
  // "23 August 2026": a bare DD-MM-YYYY reads ambiguously.
  const display = fmtDate(value)

  const openPicker = () => {
    const el = ref.current
    if (!el) return
    try { el.showPicker() } catch { el.focus() }
  }

  return (
    // The click only opens the calendar sooner; the real <input> inside is
    // focusable and keyboard-operable on its own.
    // eslint-disable-next-line jsx-a11y/click-events-have-key-events, jsx-a11y/no-static-element-interactions
    <div className={`inp datefield ${className}`.trim()} style={style} onClick={openPicker}>
      <span className={display ? 'datefield-value' : 'datefield-placeholder'}>
        {display || placeholder}
      </span>
      <input
        ref={ref}
        type="date"
        className="datefield-native"
        id={id}
        required={required}
        value={value || ''}
        onChange={e => onChange(e.target.value)}
        aria-label={label}
      />
    </div>
  )
}
