import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { StrictMode } from 'react'
import { MemoryRouter } from 'react-router-dom'
import Dashboard from './Dashboard'
import api, { clearApiCache } from '../api/client'
import { resetLanding } from '../landing'
import { SettingsProvider } from '../contexts/SettingsContext'

const DASH = {
  balance: 1000, monthIncome: 2000, monthExpense: 500, monthNet: 1500, incomeCount: 1, expenseCount: 2,
  savingsRatePct: 75, expenseByCategory: [], incomeByCategory: [], budgets: [],
}
const CATS = [{ id: 1, name: 'Food' }]

function setup() {
  vi.spyOn(api, 'get').mockImplementation(url =>
    Promise.resolve({ data: url.startsWith('/expense-categories') ? CATS : DASH }))
  vi.spyOn(api, 'post').mockResolvedValue({ data: {} })
  return render(<StrictMode><MemoryRouter><Dashboard /></MemoryRouter></StrictMode>)
}

const popup = () => screen.queryByRole('heading', { name: 'Log an expense' })

describe('Dashboard add-expense popup', () => {
  beforeEach(() => { vi.restoreAllMocks(); clearApiCache() })

  it.each(['/', '/dashboard'])('opens on a fresh load of %s (even under StrictMode)', async path => {
    resetLanding(path)
    setup()
    expect(await screen.findByRole('heading', { name: 'Log an expense' })).toBeInTheDocument()
  })

  it('does not open when the app was loaded on another page', async () => {
    resetLanding('/expenses')
    setup()
    await screen.findByText('In your pocket')
    expect(popup()).not.toBeInTheDocument()
  })

  it('opens only once per page load, not on later visits to Home', async () => {
    resetLanding('/')
    const first = setup()
    await screen.findByRole('heading', { name: 'Log an expense' })
    first.unmount()
    setup()
    await screen.findByText('In your pocket')
    expect(popup()).not.toBeInTheDocument()
  })

  it('loads categories into the popup', async () => {
    resetLanding('/')
    setup()
    expect(await screen.findByRole('option', { name: 'Food' })).toBeInTheDocument()
  })

  it('saves an expense and refreshes the dashboard', async () => {
    resetLanding('/')
    setup()
    await screen.findByRole('option', { name: 'Food' })
    const dashCalls = () => api.get.mock.calls.filter(([u]) => u.startsWith('/dashboard')).length
    const before = dashCalls()
    await userEvent.selectOptions(screen.getByDisplayValue('Select category…'), 'Food')
    await userEvent.type(screen.getByPlaceholderText('0'), '80')
    await userEvent.click(screen.getByRole('button', { name: 'Log it' }))
    await waitFor(() => expect(api.post).toHaveBeenCalledWith('/expenses', expect.objectContaining({ category: 'Food', amount: 80 })))
    await waitFor(() => expect(popup()).not.toBeInTheDocument())
    await waitFor(() => expect(dashCalls()).toBeGreaterThan(before))
  })

  it('closes with "Never mind"', async () => {
    resetLanding('/')
    setup()
    await userEvent.click(await screen.findByRole('button', { name: 'Never mind' }))
    expect(popup()).not.toBeInTheDocument()
  })

  it('respects the "open Log an expense" setting when it is off', async () => {
    resetLanding('/')
    vi.spyOn(api, 'get').mockImplementation(url => Promise.resolve({
      data: url === '/settings' ? { currencySymbol: '$', density: 'Comfortable', showTrend: false, autoOpenAddExpense: false }
        : url.startsWith('/expense-categories') ? CATS : DASH,
    }))
    render(<MemoryRouter><SettingsProvider><Dashboard /></SettingsProvider></MemoryRouter>)
    expect(await screen.findByText('$1,000')).toBeInTheDocument()
    expect(popup()).not.toBeInTheDocument()
  })

  it('shows a retry when the dashboard fails to load', async () => {
    resetLanding('/expenses')
    let fail = true
    vi.spyOn(api, 'get').mockImplementation(url =>
      url.startsWith('/dashboard?') && fail ? Promise.reject(new Error('down')) : Promise.resolve({ data: DASH }))
    render(<MemoryRouter><Dashboard /></MemoryRouter>)
    expect(await screen.findByText(/Couldn’t load your dashboard/)).toBeInTheDocument()
    fail = false
    await userEvent.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('In your pocket')).toBeInTheDocument()
  })

  it.each([[true, 1], [false, 0]])('showTrend=%s controls the 6-month chart', async (showTrend, shown) => {
    resetLanding('/expenses')
    const get = vi.spyOn(api, 'get').mockImplementation(url => Promise.resolve({
      data: url === '/settings' ? { currencySymbol: '৳', density: 'Comfortable', showTrend, autoOpenAddExpense: false }
        : url === '/dashboard/trend' ? { points: [{ month: '2026-11', income: 10, expense: 5 }, { month: '2026-12', income: 20, expense: 8 }] }
        : DASH,
    }))
    render(<MemoryRouter><SettingsProvider><Dashboard /></SettingsProvider></MemoryRouter>)
    await screen.findByText('In your pocket')
    await waitFor(() => expect(screen.queryAllByRole('heading', { name: 'Last 6 months' })).toHaveLength(shown))
    expect(get.mock.calls.some(([u]) => u === '/dashboard/trend')).toBe(showTrend)
  })
})
