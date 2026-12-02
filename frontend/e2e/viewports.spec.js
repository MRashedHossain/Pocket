import { test, expect } from '@playwright/test'
import { mockApi, signIn, PAGES, EXPENSES, expectNoHorizontalScroll } from './fixtures'

// Every main page at phone, tablet and desktop widths: renders, and nothing
// pushes the page wider than the screen.
for (const width of [375, 768, 1024, 1280]) {
  test.describe(`${width}px`, () => {
    test.use({ viewport: { width, height: 900 } })
    for (const { path, heading } of PAGES) {
      test(`${path} fits the screen`, async ({ page }) => {
        await signIn(page)
        await mockApi(page)
        await page.goto(path)
        await expect(page.getByRole('heading', { level: 1, name: heading })).toBeVisible()
        await page.waitForLoadState('networkidle')
        await expectNoHorizontalScroll(page, expect)
      })
    }
  })
}

test.describe('phone 375×812', () => {
  test.use({ viewport: { width: 375, height: 812 } })

  test.beforeEach(async ({ page }) => {
    await signIn(page)
    await mockApi(page)
  })

  test('at least 6 expense rows are visible above the fold', async ({ page }) => {
    await page.goto('/expenses')
    const rows = page.locator('tr.entry-row')
    await expect(rows).toHaveCount(EXPENSES.length)
    const navTop = await page.locator('.bottom-nav').evaluate(n => n.getBoundingClientRect().top)
    const fullyVisible = await rows.evaluateAll((trs, limit) =>
      trs.filter(tr => { const r = tr.getBoundingClientRect(); return r.top >= 0 && r.bottom <= limit }).length, navTop)
    expect(fullyVisible).toBeGreaterThanOrEqual(6)
    await expectNoHorizontalScroll(page, expect)
  })

  test('a row reads as two lines: category and amount, then date · method · note', async ({ page }) => {
    await page.goto('/expenses')
    const row = page.locator('tr.entry-row').nth(1) // has a note
    const box = await row.boundingBox()
    expect(box.height).toBeLessThan(80)
    const top = async sel => (await row.locator(sel).boundingBox()).y
    expect(Math.abs(await top('.cell-title') - await top('.cell-amount'))).toBeLessThan(6)
    expect(await top('[data-label="Date"]')).toBeGreaterThan(await top('.cell-title') + 10)
    expect(Math.abs(await top('[data-label="Date"]') - await top('[data-label="Note"]'))).toBeLessThan(6)
    // Desktop-only Delete is hidden; the row itself is the edit target.
    await expect(row.getByRole('button', { name: /^Delete/ })).toBeHidden()
  })

  test('tapping a row opens Edit, and Delete lives in the form', async ({ page }) => {
    await page.goto('/expenses')
    await page.locator('tr.entry-row').first().click() // lands on the stretched Edit button
    const dialog = page.getByRole('dialog', { name: 'Edit expense' })
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', { name: 'Delete' }).click()
    await expect(page.getByRole('alertdialog', { name: 'Delete this expense?' })).toBeVisible()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click()
    await expect(dialog).toBeVisible()
  })

  test('the period picker is one compact button that opens a sheet', async ({ page }) => {
    await page.goto('/expenses')
    await expect(page.locator('.period-full')).toBeHidden()
    const trigger = page.getByRole('button', { name: /change period/i })
    await expect(trigger).toBeVisible()
    await expect(trigger).toHaveText(/^[A-Z][a-z]{2} \d{4}, change period$/)
    await trigger.click()
    const sheet = page.getByRole('dialog', { name: 'Show' })
    await expect(sheet).toBeVisible()
    await sheet.getByRole('button', { name: 'day' }).click()
    await sheet.getByRole('button', { name: 'Done' }).click()
    await expect(trigger).toHaveText(/^\d{1,2} [A-Z][a-z]{2} \d{4}, change period$/)
  })

  test('controls take at least a 44×44 tap', async ({ page }) => {
    await page.goto('/settings')
    const del = page.getByRole('button', { name: /^Delete Food$/ })
    const hit = await del.evaluate(b => {
      const r = b.getBoundingClientRect(); const a = getComputedStyle(b, '::after')
      return { w: Math.max(r.width, parseFloat(a.width) || 0), h: Math.max(r.height, parseFloat(a.height) || 0) }
    })
    expect(hit.w).toBeGreaterThanOrEqual(44)
    expect(hit.h).toBeGreaterThanOrEqual(44)
    for (const item of await page.locator('.bottom-nav-item').all()) {
      const r = await item.boundingBox()
      expect(r.width).toBeGreaterThanOrEqual(44)
      expect(r.height).toBeGreaterThanOrEqual(44)
    }
  })
})

test.describe('tablet 900px', () => {
  test.use({ viewport: { width: 900, height: 1000 } })

  test('the sidebar is icon-only and the dashboard is one column', async ({ page }) => {
    await signIn(page)
    await mockApi(page)
    await page.goto('/dashboard')
    await expect(page.getByRole('heading', { level: 1, name: 'Dashboard' })).toBeVisible()
    const side = await page.locator('aside.side').boundingBox()
    expect(side.width).toBeLessThanOrEqual(96)
    // Labels are visually hidden but still name the links.
    await expect(page.locator('aside').getByRole('link', { name: 'Expenses' })).toBeVisible()
    const cards = page.locator('.section-grid-2 > section')
    const [a, b] = [await cards.nth(0).boundingBox(), await cards.nth(1).boundingBox()]
    expect(b.y).toBeGreaterThan(a.y + a.height - 1)
  })
})

test('a long category name in the donut legend can be read in full', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  await page.goto('/dashboard')
  const name = 'Children’s school fees and supplies'
  const legend = page.getByRole('button', { name })
  await expect(legend).toHaveAttribute('title', name)
  await legend.click()
  await expect(legend).toHaveClass(/full/)
})
