// A full read-only mock of the API, with enough data on every page to
// exercise its layout: many expense rows, long category names, open and
// settled IOUs, budgets, accounts and a project.
export const USER = { id: 1, name: 'Test Person', email: 't@example.com' }

const EXPENSE_CATS = ['Food', 'Transport', 'Groceries', 'Bills', 'Health', 'Shopping', 'Children’s school fees and supplies']
  .map((name, i) => ({ id: `e${i}`, name }))
const INCOME_CATS = ['Salary', 'Freelance', 'Other'].map((name, i) => ({ id: `i${i}`, name }))
const DEBT_CATS = ['Friends', 'Family'].map((name, i) => ({ id: `d${i}`, name }))

const METHODS = ['Cash', 'bKash', 'Card', 'Bank transfer']
export const EXPENSES = Array.from({ length: 14 }, (_, i) => ({
  id: i + 1,
  date: `2026-12-${String(14 - i).padStart(2, '0')}`,
  category: EXPENSE_CATS[i % EXPENSE_CATS.length].name,
  amount: 120 + i * 35,
  note: i % 3 === 0 ? '' : `Lunch with the team near the office, item ${i + 1}`,
  method: METHODS[i % METHODS.length],
}))
const INCOME = [
  { id: 1, date: '2026-12-01', category: 'Salary', amount: 85000, note: 'December salary' },
  { id: 2, date: '2026-12-05', category: 'Freelance', amount: 12000, note: '' },
]
const DEBTS = [
  { id: 1, person: 'Rahim', kind: 'lent', category: 'Friends', amount: 5000, paidAmount: 1000, remaining: 4000, due: '2026-12-20', note: 'Rent help', settled: false },
  { id: 2, person: 'Karim', kind: 'borrowed', category: 'Family', amount: 2000, paidAmount: 0, remaining: 2000, due: '', note: '', settled: false },
  { id: 3, person: 'Nadia', kind: 'lent', category: 'Friends', amount: 800, paidAmount: 800, remaining: 0, due: '', note: 'Tickets', settled: true },
]
const BUDGETS = [
  { id: 1, category: 'Food', month: '2026-12', limit: 8000, spent: 6500, remaining: 1500, overLimit: false },
  { id: 2, category: 'Transport', month: '2026-12', limit: 2000, spent: 2600, remaining: -600, overLimit: true },
]
const ACCOUNTS = [
  { id: 1, name: 'Wallet', type: 'cash', balance: 3200, note: '' },
  { id: 2, name: 'bKash', type: 'mobile_banking', balance: 15400, note: 'Personal MFS' },
]
// GET /projects/:id carries the contributions; the list only has totals.
const PROJECT_DETAIL = {
  id: 1, name: 'Sylhet trip', target: 40000, note: 'Four families, three nights', members: ['Test Person', 'Rahim'],
  contributions: [{ id: 1, member: 'Rahim', kind: 'credit', amount: 5000, txn: 'TXN1', note: '', date: '2026-12-02' }],
}
const PROJECTS = [{
  id: 1, name: 'Sylhet trip', target: 40000, note: 'Four families, three nights', members: ['Test Person', 'Rahim'],
  totalCredit: 5000, totalDebit: 0, total: 5000, contributionCount: 1,
}]

const total = xs => xs.reduce((s, x) => s + x.amount, 0)
const DASHBOARD = {
  balance: total(INCOME) - total(EXPENSES), monthIncome: total(INCOME), monthExpense: total(EXPENSES),
  monthNet: total(INCOME) - total(EXPENSES), incomeCount: INCOME.length, expenseCount: EXPENSES.length, savingsRatePct: 62,
  expenseByCategory: EXPENSE_CATS.map((c, i) => ({ category: c.name, amount: 1000 - i * 100, pct: 14 })),
  incomeByCategory: [{ category: 'Salary', amount: 85000, pct: 88 }, { category: 'Freelance', amount: 12000, pct: 12 }],
  budgets: BUDGETS, debts: { lent: 4000, borrowed: 2000, net: 2000 },
}
const TREND = { points: ['2026-07', '2026-08', '2026-09', '2026-10', '2026-11', '2026-12'].map((month, i) => ({ month, income: 80000 + i * 1000, expense: 40000 + i * 2000 })) }

export async function mockApi(page, { settings = {} } = {}) {
  await page.route('**/api/v1/**', async route => {
    const req = route.request()
    const path = new URL(req.url()).pathname.replace('/api/v1', '')
    const json = (data, status = 200) => route.fulfill({ status, json: data })
    if (req.method() !== 'GET') return json({}, 200)
    const table = {
      '/auth/me': USER,
      '/settings': { currencySymbol: '৳', density: 'Comfortable', showTrend: true, autoOpenAddExpense: false, ...settings },
      '/expense-categories': EXPENSE_CATS,
      '/income/categories': INCOME_CATS,
      '/debt-categories': DEBT_CATS,
      '/expenses': EXPENSES,
      '/income': INCOME,
      '/debts': DEBTS,
      '/budgets': BUDGETS,
      '/accounts': ACCOUNTS,
      '/projects': PROJECTS,
      '/dashboard': DASHBOARD,
      '/dashboard/trend': TREND,
    }
    if (path === '/projects/1') return json(PROJECT_DETAIL)
    return json(table[path] ?? [])
  })
}

export const signIn = page => page.addInitScript(() => localStorage.setItem('token', 'test-token'))

// Each signed-in page and a heading that shows it has rendered.
export const PAGES = [
  { path: '/dashboard', heading: 'Dashboard' },
  { path: '/expenses', heading: 'Expenses' },
  { path: '/income', heading: 'Income' },
  { path: '/debts', heading: 'IOUs' },
  { path: '/budgets', heading: 'Budgets' },
  { path: '/accounts', heading: 'Accounts & Wallets' },
  { path: '/projects', heading: 'Projects' },
  { path: '/settings', heading: 'Settings' },
]

// Nothing on the page may be wider than the viewport.
export async function expectNoHorizontalScroll(page, expect) {
  const { scroll, client } = await page.evaluate(() => ({
    scroll: document.documentElement.scrollWidth, client: document.documentElement.clientWidth,
  }))
  expect(scroll, 'page scrolls sideways').toBeLessThanOrEqual(client)
}
