import { test, expect } from '@playwright/test'
import { mockApi, signIn } from './fixtures'

// A page that can't load (here: its code chunk fails, as after a deploy)
// shows "Something went wrong · Reload" inside the app shell, and the rest of
// the app keeps working.
test('a broken page shows a Reload screen and the nav still works', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  await page.route('**/src/pages/Budgets.jsx*', route => route.abort())
  page.on('pageerror', () => {})

  await page.goto('/budgets')
  const alert = page.getByRole('alert').filter({ hasText: 'Something went wrong' })
  await expect(alert).toBeVisible()
  await expect(alert.getByRole('button', { name: 'Reload' })).toBeVisible()

  await page.getByRole('navigation', { name: 'Main' }).first().getByRole('link', { name: /Dashboard|Home/ }).first().click()
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  await expect(page.getByText('Something went wrong')).toHaveCount(0)
})
