import { test, expect } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'
import { mockApi, signIn } from './fixtures'

const NOTIFS = [
  { id: 'n1', kind: 'budget_over', title: 'Transport budget is over', body: 'You’ve spent ৳2,600 of your ৳2,000 Transport budget for December 2026.', link: '/budgets', source: 'system', createdAt: new Date(Date.now() - 5 * 60e3).toISOString(), readAt: null },
  { id: 'n2', kind: 'admin', title: 'Scheduled maintenance', body: 'Pocket will be offline for 10 minutes tonight.', link: null, source: 'admin', createdAt: new Date(Date.now() - 3600e3).toISOString(), readAt: null },
  { id: 'n3', kind: 'iou_due', title: 'IOU due tomorrow: Rahim', body: 'Rahim owes you ৳4,000, due tomorrow.', link: '/debts', source: 'system', createdAt: new Date(Date.now() - 86400e3 * 3).toISOString(), readAt: new Date().toISOString() },
]

// Notifications on top of the read-only mock: a live unread count and
// read / read-all that change it.
async function mockNotifications(page) {
  const state = { items: NOTIFS.map(n => ({ ...n })), posts: [] }
  const unread = () => state.items.filter(n => !n.readAt).length
  await page.route('**/api/v1/notifications**', route => {
    const req = route.request()
    const path = new URL(req.url()).pathname.replace('/api/v1', '')
    if (req.method() === 'GET' && path === '/notifications/unread-count') return route.fulfill({ json: { count: unread() } })
    if (req.method() === 'GET' && path === '/notifications') return route.fulfill({ json: state.items })
    state.posts.push(`${req.method()} ${path}`)
    if (path === '/notifications/read-all') state.items.forEach(n => { n.readAt ??= new Date().toISOString() })
    const m = path.match(/^\/notifications\/(\w+)\/read$/)
    if (m) state.items.find(n => n.id === m[1]).readAt = new Date().toISOString()
    return route.fulfill({ status: 204 })
  })
  return state
}

test('desktop: the bell shows the unread count and the panel clears it', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  const state = await mockNotifications(page)
  await page.goto('/dashboard')

  const bell = page.getByRole('button', { name: 'Notifications, 2 unread' })
  await expect(bell).toBeVisible()
  await bell.click()
  const panel = page.getByRole('dialog', { name: 'Notifications' })
  await expect(panel.getByText('Transport budget is over')).toBeVisible()
  await expect(panel.getByText('From Pocket')).toBeVisible()
  await expect(panel.getByText('5 min ago')).toBeVisible()

  const axe = await new AxeBuilder({ page }).include('#notifications-panel').analyze()
  expect(axe.violations.map(v => v.id)).toEqual([])

  await panel.getByRole('button', { name: 'Mark all read' }).click()
  await expect(panel.getByText('All read')).toBeVisible()
  expect(state.posts).toContain('POST /notifications/read-all')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('button', { name: 'Notifications', exact: true })).toBeVisible()
})

test('opening a notification goes to its page', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  const state = await mockNotifications(page)
  await page.goto('/dashboard')
  await page.getByRole('button', { name: /^Notifications/ }).click()
  await page.getByRole('dialog', { name: 'Notifications' }).getByText('Transport budget is over').click()
  await expect(page).toHaveURL(/\/budgets$/)
  await expect(page.getByRole('heading', { name: 'Budgets' })).toBeVisible()
  expect(state.posts).toContain('POST /notifications/n1/read')
})

test('phone: the More tab carries the badge and opens notifications', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  await signIn(page)
  await mockApi(page)
  await mockNotifications(page)
  await page.goto('/dashboard')
  await page.getByRole('button', { name: 'More, 2 unread notifications' }).click()
  await page.getByRole('dialog', { name: 'More' }).getByRole('button', { name: 'Notifications, 2 unread' }).click()
  const panel = page.getByRole('dialog', { name: 'Notifications' })
  await expect(panel.getByText('Scheduled maintenance')).toBeVisible()
  const { scroll, client } = await page.evaluate(() => ({ scroll: document.documentElement.scrollWidth, client: document.documentElement.clientWidth }))
  expect(scroll).toBeLessThanOrEqual(client)
})

test('a blocked account is signed out and told why', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  await page.route('**/api/v1/auth/me', route => route.fulfill({
    status: 403, json: { error: { code: 'account_blocked', message: 'This account has been blocked. Contact support.' } },
  }))
  await page.goto('/dashboard')
  await expect(page).toHaveURL(/\/login\?blocked=1$/)
  await expect(page.getByText('This account has been blocked. Contact support.')).toBeVisible()
  expect(await page.evaluate(() => localStorage.getItem('token'))).toBeNull()
})

test('settings: notification switches are saved', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  let patched = null
  await page.route('**/api/v1/settings', route => {
    if (route.request().method() === 'PATCH') {
      patched = route.request().postDataJSON()
      return route.fulfill({ json: { currencySymbol: '৳', density: 'Comfortable', showTrend: true, autoOpenAddExpense: false, ...patched } })
    }
    return route.fallback()
  })
  await page.goto('/settings')
  await page.getByLabel('When an IOU is due tomorrow or overdue').uncheck()
  await page.getByRole('button', { name: 'Save settings' }).click()
  await expect.poll(() => patched).toMatchObject({ notifyBudget: true, notifyIou: false })
})
