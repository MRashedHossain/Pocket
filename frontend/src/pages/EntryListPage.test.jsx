import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import EntryListPage from './EntryListPage'
import api, { clearApiCache } from '../api/client'

const CATS = [{ id: 1, name: 'Food' }, { id: 2, name: 'Transport' }]
const EXPENSES = [
  { id: 1, date: '2026-12-01', category: 'Food', amount: 500, note: 'Lunch', method: 'Cash' },
  { id: 2, date: '2026-12-02', category: 'Transport', amount: 120, note: '', method: 'bKash' },
]

function setup() {
  vi.spyOn(api, 'get').mockImplementation(url =>
    Promise.resolve({ data: url.startsWith('/expense-categories') ? CATS : EXPENSES }))
  vi.spyOn(api, 'post').mockResolvedValue({ data: {} })
  return render(<MemoryRouter><EntryListPage kind="expense" /></MemoryRouter>)
}

describe('Expenses page', () => {
  beforeEach(() => { vi.restoreAllMocks(); clearApiCache() })

  it('lists expenses and a total count', async () => {
    setup()
    expect(await screen.findByText('Lunch')).toBeInTheDocument()
    expect(screen.getByText(/2 expenses/)).toBeInTheDocument()
    expect(screen.queryByText('Log an expense')).not.toBeInTheDocument()
  })

  it('closes the modal with "Never mind"', async () => {
    setup()
    await userEvent.click(await screen.findByRole('button', { name: '+ Add expense' }))
    await userEvent.click(screen.getByText('Never mind'))
    expect(screen.queryByText('Log an expense')).not.toBeInTheDocument()
  })

  it('opens the modal from the Add expense button', async () => {
    setup()
    await userEvent.click(await screen.findByRole('button', { name: '+ Add expense' }))
    expect(screen.getByText('Log an expense')).toBeInTheDocument()
  })

  it('submits a new expense with a numeric amount', async () => {
    setup()
    await userEvent.click(await screen.findByRole('button', { name: '+ Add expense' }))
    await userEvent.selectOptions(screen.getAllByRole('combobox').find(s => s.value === '' && s.textContent.includes('Select category')), 'Food')
    await userEvent.type(screen.getByPlaceholderText('0'), '250')
    await userEvent.click(screen.getByRole('button', { name: 'Log it' }))
    await waitFor(() => expect(api.post).toHaveBeenCalled())
    const [url, body] = api.post.mock.calls[0]
    expect(url).toBe('/expenses')
    expect(body).toMatchObject({ category: 'Food', amount: 250, method: 'Cash' })
    await waitFor(() => expect(screen.queryByText('Log an expense')).not.toBeInTheDocument())
  })

  it('shows the server error when saving fails', async () => {
    setup()
    api.post.mockRejectedValue({ response: { data: { error: { message: 'Category required' } } } })
    await userEvent.click(await screen.findByRole('button', { name: '+ Add expense' }))
    await userEvent.type(screen.getByPlaceholderText('0'), '10')
    await userEvent.selectOptions(screen.getByLabelText('Category'), 'Food')
    await userEvent.click(screen.getByRole('button', { name: 'Log it' }))
    expect(await screen.findByText('Category required')).toBeInTheDocument()
  })

  it('asks for a category before calling the server', async () => {
    setup()
    await userEvent.click(await screen.findByRole('button', { name: '+ Add expense' }))
    await userEvent.type(screen.getByPlaceholderText('0'), '10')
    await userEvent.click(screen.getByRole('button', { name: 'Log it' }))
    expect(await screen.findByText('Pick a category')).toBeInTheDocument()
    expect(api.post).not.toHaveBeenCalled()
  })

  it('edits an existing expense via PATCH', async () => {
    setup()
    vi.spyOn(api, 'patch').mockResolvedValue({ data: {} })
    await screen.findByText('Lunch')
    await userEvent.click(screen.getAllByRole('button', { name: /^Edit/ })[0])
    expect(screen.getByText('Edit expense')).toBeInTheDocument()
    const amount = screen.getByPlaceholderText('0')
    expect(amount).toHaveValue(500)
    await userEvent.clear(amount)
    await userEvent.type(amount, '650')
    await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
    await waitFor(() => expect(api.patch).toHaveBeenCalledWith('/expenses/1', expect.objectContaining({ amount: 650, category: 'Food' })))
  })

  it('filters by category and shows the overview row', async () => {
    setup()
    await screen.findByText('Lunch')
    await userEvent.selectOptions(screen.getByDisplayValue('All categories'), 'Food')
    expect(screen.getByText(/1 expense · /)).toBeInTheDocument()
    expect(screen.getAllByText('৳500').length).toBeGreaterThan(0)
    expect(screen.queryByText('bKash')).not.toBeInTheDocument()
  })
})

const SOURCES = [{ id: 1, name: 'Salary' }, { id: 2, name: 'Freelance' }]
const INCOME = [
  { id: 7, date: '2026-12-01', category: 'Salary', amount: 85000, note: 'December salary' },
  { id: 8, date: '2026-12-05', category: 'Freelance', amount: 12000, note: '' },
]

function setupIncome() {
  vi.spyOn(api, 'get').mockImplementation(url =>
    Promise.resolve({ data: url.startsWith('/income/categories') ? SOURCES : INCOME }))
  vi.spyOn(api, 'post').mockResolvedValue({ data: {} })
  return render(<MemoryRouter><EntryListPage kind="income" /></MemoryRouter>)
}

describe('Income page (same component, kind="income")', () => {
  beforeEach(() => { vi.restoreAllMocks(); clearApiCache() })

  it('lists income with its own words and no Method column', async () => {
    setupIncome()
    expect(await screen.findByText('December salary')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Income' })).toBeInTheDocument()
    expect(screen.getByText(/2 payments/)).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'Source' })).toBeInTheDocument()
    expect(screen.queryByRole('columnheader', { name: 'Method' })).not.toBeInTheDocument()
    expect(api.get).toHaveBeenCalledWith(expect.stringMatching(/^\/income\?month=/))
  })

  it('logs income to /income without a method', async () => {
    setupIncome()
    await userEvent.click(await screen.findByRole('button', { name: '+ Add income' }))
    expect(screen.getByText('Log income')).toBeInTheDocument()
    expect(screen.queryByLabelText('Method')).not.toBeInTheDocument()
    await userEvent.type(screen.getByPlaceholderText('0'), '5000')
    await userEvent.click(screen.getByRole('button', { name: 'Log it' }))
    expect(await screen.findByText('Pick a source')).toBeInTheDocument()
    await userEvent.selectOptions(screen.getByLabelText('Source'), 'Freelance')
    await userEvent.click(screen.getByRole('button', { name: 'Log it' }))
    await waitFor(() => expect(api.post).toHaveBeenCalled())
    const [url, body] = api.post.mock.calls[0]
    expect(url).toBe('/income')
    expect(body).toMatchObject({ category: 'Freelance', amount: 5000 })
    expect(body).not.toHaveProperty('method')
  })

  it('edits income via PATCH /income/:id', async () => {
    setupIncome()
    vi.spyOn(api, 'patch').mockResolvedValue({ data: {} })
    await screen.findByText('December salary')
    await userEvent.click(screen.getAllByRole('button', { name: /^Edit Salary/ })[0])
    expect(screen.getByText('Edit income')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Save changes' }))
    await waitFor(() => expect(api.patch).toHaveBeenCalledWith('/income/7', expect.objectContaining({ amount: 85000, category: 'Salary' })))
  })
})
