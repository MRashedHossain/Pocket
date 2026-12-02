import { test, expect } from '@playwright/test'

const USER = { id: '1', name: 'Test', email: 't@example.com' }

test('wrong password shows the error and stays on /login', async ({ page }) => {
  let loads = 0
  page.on('load', () => loads++)
  await page.route('**/api/v1/auth/login', r => r.fulfill({
    status: 401, json: { error: { code: 'unauthorized', message: 'Invalid credentials' } },
  }))
  await page.goto('/login')
  await page.fill('#email', 't@example.com')
  await page.fill('#password', 'wrong-password')
  await page.getByRole('button', { name: 'Let me in' }).click()

  await expect(page.getByText('Invalid credentials')).toBeVisible()
  await expect(page).toHaveURL(/\/login$/)
  await expect(page.locator('#email')).toHaveValue('t@example.com') // form not wiped by a reload
  expect(loads).toBe(1)
})

test('correct password signs in and lands on the dashboard', async ({ page }) => {
  await page.route('**/api/v1/**', r => {
    const path = new URL(r.request().url()).pathname
    if (path.endsWith('/auth/login')) return r.fulfill({ json: { token: 'tok', user: USER } })
    if (path.endsWith('/auth/me')) return r.fulfill({ json: USER })
    return r.fulfill({ json: path.endsWith('/dashboard') ? { expenseByCategory: [], incomeByCategory: [], budgets: [] } : [] })
  })
  await page.goto('/login')
  await page.fill('#email', 't@example.com')
  await page.fill('#password', 'right-password')
  await page.getByRole('button', { name: 'Let me in' }).click()
  await expect(page).toHaveURL(/\/dashboard$/)
  expect(await page.evaluate(() => localStorage.getItem('token'))).toBe('tok')
})

test('an expired session still redirects to /login', async ({ page }) => {
  await page.addInitScript(() => { if (!sessionStorage.getItem('seeded')) { localStorage.setItem('token', 'expired'); sessionStorage.setItem('seeded', '1') } })
  await page.route('**/api/v1/**', r => r.fulfill({
    status: 401, json: { error: { code: 'unauthorized', message: 'Invalid token' } },
  }))
  await page.goto('/expenses')
  await expect(page).toHaveURL(/\/login$/)
  expect(await page.evaluate(() => localStorage.getItem('token'))).toBeNull()
})
