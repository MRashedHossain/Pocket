import { test, expect } from '@playwright/test'

const USER = { id: 1, name: 'Test', email: 't@example.com' }

// Stateful mock: expenses and expense categories, with the server's 409
// "category_in_use" contract for deleting a category that has entries.
async function mockApi(page, { settings = {} } = {}) {
  const state = {
    expenses: [{ id: 1, date: '2026-12-01', category: 'Food', amount: 500, note: 'Lunch', method: 'Cash' }],
    cats: [{ id: 'c1', name: 'Food' }, { id: 'c2', name: 'Transport' }],
    calls: [],
  }
  await page.route('**/api/v1/**', async route => {
    const req = route.request()
    const url = new URL(req.url())
    const path = url.pathname.replace('/api/v1', '')
    const method = req.method()
    state.calls.push(`${method} ${path}${url.search}`)
    const json = (data, status = 200) => route.fulfill({ status, json: data })
    if (path === '/auth/me') return json(USER)
    if (path === '/settings') return json({ currencySymbol: '৳', density: 'Comfortable', showTrend: false, autoOpenAddExpense: false, ...settings })
    if (path === '/expense-categories') return json(state.cats)
    if (path === '/expenses' && method === 'GET') return json(state.expenses)
    if (path === '/expenses' && method === 'POST') {
      const e = { id: 100 + state.expenses.length, ...req.postDataJSON() }
      state.expenses.push(e)
      return json(e, 201)
    }
    const del = path.match(/^\/expenses\/(\d+)$/)
    if (del && method === 'DELETE') {
      state.expenses = state.expenses.filter(e => e.id !== Number(del[1]))
      return route.fulfill({ status: 204 })
    }
    const cat = path.match(/^\/settings\/categories\/(\w+)$/)
    if (cat && method === 'DELETE') {
      const c = state.cats.find(x => x.id === cat[1])
      const moveTo = url.searchParams.get('moveTo')
      const inUse = state.expenses.filter(e => e.category === c.name).length
      if (inUse && !moveTo) {
        return json({ error: { code: 'category_in_use', message: 'Category is in use', inUse } }, 409)
      }
      const to = state.cats.find(x => x.id === moveTo)
      if (to) state.expenses.forEach(e => { if (e.category === c.name) e.category = to.name })
      state.cats = state.cats.filter(x => x.id !== c.id)
      return route.fulfill({ status: 204 })
    }
    return json([])
  })
  return state
}

const signIn = page => page.addInitScript(() => localStorage.setItem('token', 'test-token'))

test('deleting an expense asks first, and Undo brings it back', async ({ page }) => {
  await signIn(page)
  const state = await mockApi(page)
  await page.goto('/expenses')
  await expect(page.getByText('Lunch')).toBeVisible()

  await page.getByRole('button', { name: 'Delete' }).click()
  const dialog = page.getByRole('alertdialog', { name: 'Delete this expense?' })
  await expect(dialog).toContainText('৳500 · Food')
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()
  expect(state.calls.some(c => c.startsWith('DELETE'))).toBe(false)

  await page.getByRole('button', { name: 'Delete' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByText('Expense deleted')).toBeVisible()
  await expect(page.getByText('Lunch')).toBeHidden()

  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(page.getByText('Lunch')).toBeVisible()
})

test('deleting a category in use offers to move its entries', async ({ page }) => {
  await signIn(page)
  const state = await mockApi(page)
  await page.goto('/settings')
  await page.getByRole('button', { name: 'Delete Food' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()

  await expect(page.getByText('1 entry uses this category.')).toBeVisible()
  await expect(page.getByLabel('Move entries to')).toHaveValue('c2')
  await page.getByRole('button', { name: 'Move and delete' }).click()
  await expect(page.getByText('Moved entries to Transport and deleted Food')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Delete Food' })).toBeHidden()
  expect(state.calls).toContain('DELETE /settings/categories/c1?moveTo=c2')
  expect(state.expenses[0].category).toBe('Transport')
})

test('the user currency symbol is used across pages', async ({ page }) => {
  await signIn(page)
  await mockApi(page, { settings: { currencySymbol: '$' } })
  await page.goto('/expenses')
  await expect(page.getByRole('cell', { name: '$500' })).toBeVisible()
})

test.describe('mobile', () => {
  test.use({ viewport: { width: 375, height: 760 } })

  test('the add button sits beside the page title', async ({ page }) => {
    await signIn(page)
    await mockApi(page)
    await page.goto('/expenses')
    const title = await page.getByRole('heading', { name: 'Expenses' }).boundingBox()
    const add = await page.getByRole('button', { name: '+ Add expense' }).boundingBox()
    expect(add.x).toBeGreaterThan(title.x + title.width)
    expect(Math.abs(add.y - title.y)).toBeLessThan(40)
    expect(add.x + add.width).toBeLessThanOrEqual(375)
  })
})
