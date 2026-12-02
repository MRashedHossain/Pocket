import { test, expect } from '@playwright/test'

const USER = { id: 1, name: 'Test', email: 't@example.com' }
const CATS = [{ id: 1, name: 'Food' }, { id: 2, name: 'Transport' }]
const DASH = {
  balance: 1000, monthIncome: 2000, monthExpense: 500, monthNet: 1500, incomeCount: 1, expenseCount: 1,
  savingsRatePct: 75, expenseByCategory: [], incomeByCategory: [], budgets: [],
}

// Stateful in-memory API so create -> list round-trips work without a backend.
async function mockApi(page) {
  const expenses = [{ id: 1, date: '2026-12-01', category: 'Food', amount: 500, note: 'Lunch', method: 'Cash' }]
  const posted = []
  let dashboardHits = 0
  await page.route('**/api/v1/**', async route => {
    const req = route.request()
    const path = new URL(req.url()).pathname.replace('/api/v1', '')
    const json = data => route.fulfill({ json: data })
    if (path === '/auth/me') return json(USER)
    if (path === '/auth/login') return json({ token: 'test-token', user: USER })
    if (path === '/expense-categories') return json(CATS)
    if (path === '/dashboard') { dashboardHits++; return json(DASH) }
    if (path === '/expenses' && req.method() === 'GET') return json(expenses)
    if (path === '/expenses' && req.method() === 'POST') {
      const body = req.postDataJSON()
      posted.push(body)
      expenses.push({ id: 99, note: '', ...body })
      return json({ id: 99 })
    }
    return json([])
  })
  return { posted, dashboardHits: () => dashboardHits }
}

const signIn = page => page.addInitScript(() => localStorage.setItem('token', 'test-token'))
const popup = page => page.getByRole('heading', { name: 'Log an expense' })

test.describe('add expense popup on homepage load', () => {
  test('opening / lands on the dashboard with the popup open', async ({ page }) => {
    await signIn(page); await mockApi(page)
    await page.goto('/')
    await expect(page).toHaveURL(/\/dashboard$/)
    await expect(popup(page)).toBeVisible()
  })

  test('reloading the homepage opens the popup again', async ({ page }) => {
    await signIn(page); await mockApi(page)
    await page.goto('/')
    await page.getByRole('button', { name: 'Never mind' }).click()
    await expect(popup(page)).toBeHidden()
    await page.reload()
    await expect(page).toHaveURL(/\/dashboard$/)
    await expect(popup(page)).toBeVisible()
  })

  test('loading /dashboard directly opens the popup', async ({ page }) => {
    await signIn(page); await mockApi(page)
    await page.goto('/dashboard')
    await expect(popup(page)).toBeVisible()
  })

  test('navigating to Home inside the app does not reopen it', async ({ page }) => {
    await signIn(page); await mockApi(page)
    await page.goto('/')
    await page.getByRole('button', { name: 'Never mind' }).click()
    await page.locator('a[href="/expenses"]').first().click()
    await expect(page).toHaveURL(/\/expenses$/)
    await page.locator('a[href="/dashboard"]').first().click()
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
    await expect(popup(page)).toBeHidden()
  })

  test('loading another page does not open it', async ({ page }) => {
    await signIn(page); await mockApi(page)
    await page.goto('/expenses')
    await expect(page.getByText('Lunch')).toBeVisible()
    await expect(popup(page)).toBeHidden()
  })

  test('can log an expense straight from the popup', async ({ page }) => {
    await signIn(page)
    const api = await mockApi(page)
    await page.goto('/')
    const modal = page.locator('.modal-box')
    await modal.locator('select').first().selectOption('Transport')
    await modal.getByPlaceholder('0').fill('75')
    await modal.getByPlaceholder('What was it for?').fill('Rickshaw')
    const hitsBefore = api.dashboardHits()
    await modal.getByRole('button', { name: 'Log it' }).click()
    await expect(modal).toBeHidden()
    expect(api.posted[0]).toMatchObject({ category: 'Transport', amount: 75, note: 'Rickshaw' })
    await expect.poll(api.dashboardHits).toBeGreaterThan(hitsBefore)
    await page.locator('a[href="/expenses"]').first().click()
    await expect(page.getByText('Rickshaw')).toBeVisible()
  })

  test('signed-out users go to login with no popup', async ({ page }) => {
    await mockApi(page)
    await page.goto('/')
    await expect(page).toHaveURL(/\/login$/)
    await expect(popup(page)).toBeHidden()
  })
})
