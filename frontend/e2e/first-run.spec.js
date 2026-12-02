import { test, expect } from '@playwright/test'

// A brand-new account: the server seeds default categories at register, the
// app greets the user with "Log an expense", and the first expense lands on
// the dashboard.
test('register, log the first expense from the popup, see it on the dashboard', async ({ page }) => {
  const USER = { id: 'u1', name: 'New Person', email: 'new@example.com' }
  const SEEDED = ['Food', 'Transport', 'Groceries', 'Bills', 'Health', 'Shopping', 'Other'].map((name, i) => ({ id: `c${i}`, name }))
  let spent = 0
  const posted = []
  await page.route('**/api/v1/**', async route => {
    const req = route.request()
    const path = new URL(req.url()).pathname.replace('/api/v1', '')
    const json = (data, status = 200) => route.fulfill({ status, json: data })
    if (path === '/auth/register') return json({ token: 'tok', user: USER }, 201)
    if (path === '/auth/me') return json(USER)
    if (path === '/settings') return json({ currencySymbol: '৳', density: 'Comfortable', showTrend: false, autoOpenAddExpense: true })
    if (path === '/expense-categories') return json(SEEDED)
    if (path === '/expenses' && req.method() === 'POST') {
      const body = req.postDataJSON(); posted.push(body); spent += body.amount
      return json({ id: 'e1', ...body }, 201)
    }
    if (path === '/dashboard') {
      return json({ balance: -spent, monthIncome: 0, monthExpense: spent, monthNet: -spent, incomeCount: 0, expenseCount: posted.length,
        savingsRatePct: 0, expenseByCategory: [], incomeByCategory: [], budgets: [], debts: { lent: 0, borrowed: 0, net: 0 } })
    }
    return json([])
  })

  await page.goto('/register')
  await page.getByLabel('Full name').fill('New Person')
  await page.getByLabel('Email').fill('new@example.com')
  await page.getByLabel('Password').fill('secret123')
  await page.getByRole('button', { name: /create|sign up|register/i }).click()

  await expect(page).toHaveURL(/\/dashboard$/)
  await expect(page.getByRole('heading', { name: 'Log an expense' })).toBeVisible()
  await expect(page.getByLabel('Amount')).toBeFocused()
  await page.getByLabel('Amount').fill('250')
  await page.getByLabel('Category').selectOption('Food')
  await page.getByRole('button', { name: 'Log it' }).click()

  await expect(page.getByText('Logged ৳250 · Food')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Log an expense' })).toBeHidden()
  await expect(page.getByText('1 expense', { exact: true })).toBeVisible()
  expect(posted).toEqual([expect.objectContaining({ amount: 250, category: 'Food' })])
})
