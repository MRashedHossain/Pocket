import { test, expect } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'
import { mockApi, signIn, PAGES } from './fixtures'

// WCAG 2.x A/AA rules; a page passes when axe finds nothing serious or critical.
async function expectNoSeriousViolations(page, include) {
  let builder = new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
  if (include) builder = builder.include(include)
  const { violations } = await builder.analyze()
  const bad = violations.filter(v => v.impact === 'serious' || v.impact === 'critical')
  const summary = bad.map(v => `${v.id} (${v.impact}): ${v.help}\n  ${v.nodes.slice(0, 3).map(n => n.target.join(' ')).join('\n  ')}`)
  expect(summary, summary.join('\n')).toEqual([])
}

for (const viewport of [{ width: 1280, height: 900 }, { width: 375, height: 812 }]) {
  test.describe(`axe at ${viewport.width}px`, () => {
    test.use({ viewport })

    for (const { path, heading } of PAGES) {
      test(`${path} has no serious violations`, async ({ page }) => {
        await signIn(page)
        await mockApi(page)
        await page.goto(path)
        await expect(page.getByRole('heading', { level: 1, name: heading })).toBeVisible()
        await page.waitForLoadState('networkidle')
        await expectNoSeriousViolations(page)
      })
    }
  })
}

test('login and register pages have no serious violations', async ({ page }) => {
  await page.goto('/login')
  await expect(page.getByLabel('Email')).toBeVisible()
  await expectNoSeriousViolations(page)
  await page.goto('/register')
  await expect(page.getByLabel('Full name')).toBeVisible()
  await expectNoSeriousViolations(page)
})

test('the add-expense dialog is accessible and keyboard-safe', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  await page.goto('/expenses')
  const trigger = page.getByRole('button', { name: '+ Add expense' })
  await trigger.click()

  const dialog = page.getByRole('dialog', { name: 'Log an expense' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toHaveAttribute('aria-modal', 'true')
  await expect(page.getByLabel('Amount')).toBeFocused()
  expect(await page.evaluate(() => document.body.style.overflow)).toBe('hidden')
  await expectNoSeriousViolations(page, '[role="dialog"]')

  // Tab never leaves the dialog.
  for (let i = 0; i < 12; i++) {
    await page.keyboard.press('Tab')
    expect(await dialog.evaluate(d => d.contains(document.activeElement))).toBe(true)
  }
  await page.keyboard.press('Shift+Tab')
  expect(await dialog.evaluate(d => d.contains(document.activeElement))).toBe(true)

  // Escape closes it, focus goes back to the trigger, the page scrolls again.
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await expect(trigger).toBeFocused()
  expect(await page.evaluate(() => document.body.style.overflow)).toBe('')
})

test.describe('mobile "More" sheet', () => {
  test.use({ viewport: { width: 375, height: 812 } })

  test('is a dialog, reports aria-expanded, and closes on Escape', async ({ page }) => {
    await signIn(page)
    await mockApi(page)
    await page.goto('/dashboard')
    const more = page.getByRole('button', { name: 'More' })
    await expect(more).toHaveAttribute('aria-expanded', 'false')
    await more.click()
    const sheet = page.getByRole('dialog', { name: 'More' })
    await expect(sheet).toBeVisible()
    await expect(more).toHaveAttribute('aria-expanded', 'true')
    await expectNoSeriousViolations(page, '[role="dialog"]')
    await page.keyboard.press('Escape')
    await expect(sheet).toBeHidden()
    await expect(more).toHaveAttribute('aria-expanded', 'false')
    await expect(more).toBeFocused()
  })
})
