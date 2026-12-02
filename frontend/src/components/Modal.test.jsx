import { useState } from 'react'
import { describe, it, expect } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import Modal from './Modal'

function Harness({ nested = false }) {
  const [open, setOpen] = useState(false)
  const [inner, setInner] = useState(false)
  return (
    <>
      <button onClick={() => setOpen(true)}>Open</button>
      {open && (
        <Modal title="Edit thing" onClose={() => setOpen(false)}>
          <label htmlFor="f-name">Name</label>
          <input id="f-name" />
          <button type="button" onClick={() => setInner(true)}>Inner</button>
          <button type="button" onClick={() => setOpen(false)}>Close</button>
        </Modal>
      )}
      {nested && inner && (
        <Modal title="Sure?" role="alertdialog" onClose={() => setInner(false)}>
          <button type="button" onClick={() => setInner(false)}>No</button>
        </Modal>
      )}
    </>
  )
}

describe('Modal', () => {
  it('is a labelled modal dialog that takes focus on its first field', async () => {
    render(<Harness />)
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    const dialog = screen.getByRole('dialog', { name: 'Edit thing' })
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(screen.getByLabelText('Name')).toHaveFocus()
    expect(document.body.style.overflow).toBe('hidden')
  })

  it('closes on Escape and returns focus to the trigger', async () => {
    render(<Harness />)
    const trigger = screen.getByRole('button', { name: 'Open' })
    await userEvent.click(trigger)
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('dialog')).toBeNull()
    expect(trigger).toHaveFocus()
    expect(document.body.style.overflow).toBe('')
  })

  it('keeps Tab and Shift+Tab inside the dialog', async () => {
    render(<Harness />)
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    await userEvent.tab() // Inner
    await userEvent.tab() // Close
    expect(screen.getByRole('button', { name: 'Close' })).toHaveFocus()
    await userEvent.tab() // wraps
    expect(screen.getByLabelText('Name')).toHaveFocus()
    await userEvent.tab({ shift: true }) // wraps back
    expect(screen.getByRole('button', { name: 'Close' })).toHaveFocus()
  })

  it('closes on a backdrop click but not a click inside', async () => {
    render(<Harness />)
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    await userEvent.click(screen.getByLabelText('Name'))
    expect(screen.getByRole('dialog')).toBeInTheDocument()
    await userEvent.click(document.querySelector('.modal-overlay'))
    expect(screen.queryByRole('dialog')).toBeNull()
  })

  it('a stacked dialog closes alone and the page stays locked until the last one closes', async () => {
    render(<Harness nested />)
    await userEvent.click(screen.getByRole('button', { name: 'Open' }))
    await userEvent.click(screen.getByRole('button', { name: 'Inner' }))
    expect(screen.getByRole('alertdialog', { name: 'Sure?' })).toBeInTheDocument()
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('alertdialog')).toBeNull()
    expect(screen.getByRole('dialog', { name: 'Edit thing' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Inner' })).toHaveFocus()
    expect(document.body.style.overflow).toBe('hidden')
    await userEvent.keyboard('{Escape}')
    expect(document.body.style.overflow).toBe('')
  })
})
