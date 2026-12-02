import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { ToastProvider, useToast } from './Toast'
import { ConfirmProvider, useConfirm } from './ConfirmDialog'
import CategorySelect from './CategorySelect'
import TrendChart from './TrendChart'
import { SettingsProvider, useSettings } from '../contexts/SettingsContext'
import api from '../api/client'

beforeEach(() => { vi.restoreAllMocks(); document.body.className = '' })

describe('Toast', () => {
  it('shows a message with an action and dismisses it', async () => {
    const undo = vi.fn()
    function Btn() {
      const toast = useToast()
      return <button onClick={() => toast.success('Deleted', { action: { label: 'Undo', onClick: undo } })}>go</button>
    }
    render(<ToastProvider><Btn /></ToastProvider>)
    await userEvent.click(screen.getByText('go'))
    expect(screen.getByText('Deleted')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Undo' }))
    expect(undo).toHaveBeenCalledOnce()
    expect(screen.queryByText('Deleted')).not.toBeInTheDocument()
  })
})

describe('ConfirmDialog', () => {
  function Asker({ onAnswer }) {
    const confirm = useConfirm()
    return <button onClick={async () => onAnswer(await confirm({ title: 'Delete it?', confirmLabel: 'Delete', danger: true }))}>ask</button>
  }
  it('resolves true on confirm, false on cancel and Escape', async () => {
    const answers = []
    render(<ConfirmProvider><Asker onAnswer={a => answers.push(a)} /></ConfirmProvider>)
    await userEvent.click(screen.getByText('ask'))
    expect(screen.getByRole('alertdialog', { name: 'Delete it?' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Delete' })).toHaveFocus()
    await userEvent.click(screen.getByRole('button', { name: 'Delete' }))
    await userEvent.click(screen.getByText('ask'))
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    await userEvent.click(screen.getByText('ask'))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(answers).toEqual([true, false, false]))
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  })
})

describe('CategorySelect', () => {
  it('creates a category inline and selects it', async () => {
    vi.spyOn(api, 'post').mockResolvedValue({ data: { id: 'n1', name: 'Rent' } })
    const onChange = vi.fn(), onCreated = vi.fn()
    render(<CategorySelect id="c" kind="expense" cats={[{ id: 1, name: 'Food' }]} value="" onChange={onChange} onCreated={onCreated} />)
    await userEvent.selectOptions(screen.getByRole('combobox'), '+ New category…')
    await userEvent.type(screen.getByLabelText('New category name'), ' Rent {Enter}')
    expect(api.post).toHaveBeenCalledWith('/settings/categories', { name: 'Rent', kind: 'expense' })
    expect(onCreated).toHaveBeenCalledWith({ id: 'n1', name: 'Rent' })
    expect(onChange).toHaveBeenCalledWith('Rent')
    expect(screen.getByRole('combobox')).toBeInTheDocument()
  })

  it('shows the server error on a duplicate', async () => {
    vi.spyOn(api, 'post').mockRejectedValue({ response: { status: 409, data: { error: { message: 'Category already exists' } } } })
    render(<CategorySelect id="c" kind="expense" cats={[]} value="" onChange={() => {}} />)
    await userEvent.selectOptions(screen.getByRole('combobox'), '+ New category…')
    await userEvent.type(screen.getByLabelText('New category name'), 'Food{Enter}')
    expect(await screen.findByRole('alert')).toHaveTextContent('Category already exists')
  })
})

describe('SettingsProvider', () => {
  function Show() {
    const { money } = useSettings()
    return <span>{money(1234)}</span>
  }
  it('formats money with the user currency and applies compact density', async () => {
    vi.spyOn(api, 'get').mockResolvedValue({ data: { currencySymbol: 'Tk ', density: 'Compact', showTrend: true } })
    render(<SettingsProvider><Show /></SettingsProvider>)
    expect(await screen.findByText('Tk 1,234')).toBeInTheDocument()
    expect(document.body).toHaveClass('density-compact')
  })
  it('falls back to defaults if settings fail to load', async () => {
    vi.spyOn(api, 'get').mockRejectedValue(new Error('down'))
    render(<SettingsProvider><Show /></SettingsProvider>)
    expect(await screen.findByText('৳1,234')).toBeInTheDocument()
  })
})

describe('TrendChart', () => {
  it('renders an accessible table and a hover tooltip', async () => {
    const points = [{ month: '2026-11', income: 5000, expense: 3000 }, { month: '2026-12', income: 4000, expense: 4500 }]
    const { container } = render(<TrendChart points={points} money={n => `৳${n}`} />)
    expect(screen.getByRole('table')).toHaveTextContent('December 2026৳4000৳4500')
    const hits = container.querySelectorAll('rect[fill="transparent"]')
    await userEvent.hover(hits[1])
    expect(screen.getByText('৳-500')).toBeInTheDocument()
  })
})
