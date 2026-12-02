import { test, expect } from '@playwright/test'
import { signIn } from './fixtures'

const USER = { id: 1, name: 'Test', email: 't@example.com' }
const SETTINGS = { currencySymbol: '৳', density: 'Comfortable', showTrend: false, autoOpenAddExpense: false }

const debt = i => ({ id: `d${i}`, person: `Person ${i}`, kind: 'lent', category: '', amount: 100, paidAmount: 0, remaining: 100, due: null, note: '', settled: false })

async function mock(page, extra) {
  const calls = []
  await page.route('**/api/v1/**', async route => {
    const req = route.request()
    const url = new URL(req.url())
    const path = url.pathname.replace('/api/v1', '')
    calls.push(`${req.method()} ${path}${url.search}`)
    const json = (data, status = 200, headers = {}) => route.fulfill({ status, json: data, headers })
    if (path === '/auth/me') return json(USER)
    if (path === '/settings') return json(SETTINGS)
    const hit = extra(req, path, url, json) // a fulfil promise, or undefined to fall through
    if (hit !== undefined) return hit
    return json([])
  })
  return calls
}

test('IOUs: "Load more" fetches the next page by cursor until there is none', async ({ page }) => {
  await signIn(page)
  const calls = await mock(page, (req, path, url, json) => {
    if (path !== '/debts') return undefined
    const cursor = url.searchParams.get('cursor')
    if (!cursor) return json([1, 2, 3].map(debt), 200, { 'X-Next-Cursor': 'p2' })
    if (cursor === 'p2') return json([4, 5].map(debt))
    return json([])
  })
  await page.goto('/debts')
  await expect(page.getByText('Person 3')).toBeVisible()
  await expect(page.getByText('Person 4')).toHaveCount(0)
  await page.getByRole('button', { name: 'Load more IOUs' }).click()
  await expect(page.getByText('Person 5')).toBeVisible()
  await expect(page.getByText('5 open · 0 settled')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Load more IOUs' })).toHaveCount(0)
  expect(calls).toContain('GET /debts?cursor=p2')
})

test('Projects: the card shows list totals; the detail loads its contributions', async ({ page }) => {
  await signIn(page)
  const calls = await mock(page, (req, path, url, json) => {
    if (path === '/projects') {
      return json([{ id: 'p1', name: 'Trip', target: 0, note: '', members: ['Test'], totalCredit: 800, totalDebit: 120, total: 680, contributionCount: 3 }])
    }
    if (path === '/projects/p1') {
      return json({ id: 'p1', name: 'Trip', target: 0, note: '', members: ['Test'], contributions: [
        { id: 'c1', member: 'Test', kind: 'credit', amount: 800, txn: 'T1', note: '', date: '2026-12-01' },
        { id: 'c2', member: 'Test', kind: 'debit', amount: 120, txn: 'T2', note: '', date: '2026-12-02' },
      ] })
    }
    return undefined
  })
  await page.goto('/projects')
  await expect(page.getByText('৳680')).toBeVisible()
  await page.getByRole('button', { name: 'View 3 contributions' }).click()
  const dialog = page.getByRole('dialog', { name: 'Trip' })
  await expect(dialog.getByText('T2')).toBeVisible()
  expect(calls).toContain('GET /projects/p1')
})

test('Accounts: adding money posts a delta to /adjust instead of a new balance', async ({ page }) => {
  await signIn(page)
  const bodies = []
  await mock(page, (req, path, url, json) => {
    if (path === '/accounts' && req.method() === 'GET') return json([{ id: 'a1', name: 'Wallet', type: 'cash', balance: 300, note: '' }])
    if (path === '/accounts/a1' && req.method() === 'PATCH') { bodies.push(['PATCH', req.postDataJSON()]); return json({}) }
    if (path === '/accounts/a1/adjust') { bodies.push(['ADJUST', req.postDataJSON()]); return json({}) }
    return undefined
  })
  await page.goto('/accounts')
  await page.getByRole('button', { name: '− Spend' }).click()
  await page.getByLabel(/Adjust balance/).fill('120')
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('dialog')).toBeHidden()
  expect(bodies).toEqual([
    ['PATCH', { name: 'Wallet', type: 'cash', note: '' }],
    ['ADJUST', { delta: -120 }],
  ])
})
