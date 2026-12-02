import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Routes, Route } from 'react-router-dom'
import api, { clearApiCache } from '../api/client'
import NotificationsPanel from './NotificationsPanel'
import { useUnreadCount, POLL_MS } from '../lib/useNotifications'
import { fmtAgo } from '../lib/format'

const NOW = Date.parse('2026-12-10T09:00:00Z')
const ITEMS = [
  { id: 'a', kind: 'budget_over', title: 'Food budget is over', body: 'You spent ৳1,200 of ৳1,000.', link: '/budgets', source: 'system', createdAt: '2026-12-10T08:55:00Z', readAt: null },
  { id: 'b', kind: 'admin', title: 'Welcome', body: '<b>not bold</b>', link: null, source: 'admin', createdAt: '2026-12-09T09:00:00Z', readAt: null },
  { id: 'c', kind: 'iou_due', title: 'IOU due tomorrow: Rahim', body: 'Rahim owes you ৳4,000, due tomorrow.', link: '/debts', source: 'system', createdAt: '2026-12-01T09:00:00Z', readAt: '2026-12-02T09:00:00Z' },
]

function renderPanel(props = {}) {
  return render(
    <MemoryRouter initialEntries={['/dashboard']}>
      <Routes>
        <Route path="/dashboard" element={<NotificationsPanel onClose={() => {}} {...props} />} />
        <Route path="/budgets" element={<h1>Budgets page</h1>} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('NotificationsPanel', () => {
  beforeEach(() => {
    vi.restoreAllMocks(); clearApiCache()
    vi.spyOn(api, 'get').mockResolvedValue({ data: ITEMS, headers: {} })
    vi.spyOn(api, 'post').mockResolvedValue({ data: {} })
    vi.spyOn(api, 'delete').mockResolvedValue({ data: {} })
  })

  it('lists notifications as plain text, admin ones labelled', async () => {
    renderPanel()
    expect(await screen.findByText('Food budget is over')).toBeInTheDocument()
    expect(screen.getByRole('dialog', { name: 'Notifications' })).toBeInTheDocument()
    expect(screen.getByText('2 unread')).toBeInTheDocument()
    expect(screen.getByText('<b>not bold</b>')).toBeInTheDocument() // never rendered as HTML
    expect(screen.getAllByText('From Pocket')).toHaveLength(1)
  })

  it('opening one marks it read and follows its link', async () => {
    const onCountChange = vi.fn()
    renderPanel({ onCountChange })
    await userEvent.click(await screen.findByText('Food budget is over'))
    expect(api.post).toHaveBeenCalledWith('/notifications/a/read')
    expect(onCountChange).toHaveBeenCalled()
    expect(await screen.findByText('Budgets page')).toBeInTheDocument()
  })

  it('"Mark all read" clears the unread state', async () => {
    const onCountChange = vi.fn()
    renderPanel({ onCountChange })
    await userEvent.click(await screen.findByRole('button', { name: 'Mark all read' }))
    expect(api.post).toHaveBeenCalledWith('/notifications/read-all')
    expect(onCountChange).toHaveBeenCalledWith(0)
    expect(screen.getByText('All read')).toBeInTheDocument()
  })

  it('dismiss deletes one', async () => {
    renderPanel()
    await userEvent.click(await screen.findByRole('button', { name: 'Dismiss “Welcome”' }))
    expect(api.delete).toHaveBeenCalledWith('/notifications/b')
    expect(screen.queryByText('Welcome')).not.toBeInTheDocument()
  })

  it('shows an empty state', async () => {
    api.get.mockResolvedValue({ data: [], headers: {} })
    renderPanel()
    expect(await screen.findByText('You’re all caught up')).toBeInTheDocument()
  })
})

function Count() {
  const { count } = useUnreadCount()
  return <span data-testid="count">{count}</span>
}

describe('useUnreadCount', () => {
  let visibility = 'visible'
  beforeEach(() => {
    vi.restoreAllMocks(); clearApiCache()
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    visibility = 'visible'
    vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility)
  })
  afterEach(() => vi.useRealTimers())

  it('polls while visible, pauses while hidden, refreshes on return', async () => {
    let n = 0
    const get = vi.spyOn(api, 'get').mockImplementation(() => Promise.resolve({ data: { count: ++n } }))
    render(<Count />)
    await waitFor(() => expect(screen.getByTestId('count')).toHaveTextContent('1'))

    await act(async () => { vi.advanceTimersByTime(POLL_MS) })
    await waitFor(() => expect(screen.getByTestId('count')).toHaveTextContent('2'))

    visibility = 'hidden'
    await act(async () => { document.dispatchEvent(new Event('visibilitychange')) })
    const calls = get.mock.calls.length
    await act(async () => { vi.advanceTimersByTime(POLL_MS * 3) })
    expect(get.mock.calls.length).toBe(calls)

    visibility = 'visible'
    await act(async () => { document.dispatchEvent(new Event('visibilitychange')) })
    await waitFor(() => expect(get.mock.calls.length).toBe(calls + 1))
    expect(get).toHaveBeenCalledWith('/notifications/unread-count')
  })
})

describe('fmtAgo', () => {
  it('reads like a person would say it', () => {
    expect(fmtAgo('2026-12-10T08:59:30Z', NOW)).toBe('just now')
    expect(fmtAgo('2026-12-10T08:55:00Z', NOW)).toBe('5 min ago')
    expect(fmtAgo('2026-12-10T06:00:00Z', NOW)).toBe('3 h ago')
    expect(fmtAgo('2026-12-08T09:00:00Z', NOW)).toBe('2 d ago')
    expect(fmtAgo('2026-11-01T09:00:00Z', NOW)).toMatch(/November 2026$/)
    expect(fmtAgo('nope', NOW)).toBe('')
  })
})
