import { test, expect } from '@playwright/test'
import { mockApi, signIn, USER } from './fixtures'

// Routes registered after mockApi take precedence; fall back to it otherwise.
const override = (page, path, handler) =>
  page.route(`**/api/v1${path}`, route => handler(route, route.request()))

test('opening the app stores the fresh token from /auth/me', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  await override(page, '/auth/me', route => route.fulfill({ json: { ...USER, token: 'fresh-token' } }))
  await page.goto('/dashboard')
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  await expect.poll(() => page.evaluate(() => localStorage.getItem('token'))).toBe('fresh-token')
  // The token is not part of the user shown in the app.
  await expect(page.getByText('fresh-token')).toHaveCount(0)
})

test('a server error on load keeps the token; a 401 drops it', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  await override(page, '/auth/me', route => route.fulfill({ status: 500, json: { error: { code: 'server_error', message: 'x' } } }))
  await page.goto('/dashboard')
  await page.waitForLoadState('networkidle')
  expect(await page.evaluate(() => localStorage.getItem('token'))).toBe('test-token')

  await page.unroute('**/api/v1/auth/me')
  await override(page, '/auth/me', route => route.fulfill({ status: 401, json: { error: { code: 'unauthorized', message: 'x' } } }))
  await page.reload()
  await expect.poll(() => page.evaluate(() => localStorage.getItem('token'))).toBeNull()
})

test('Add member takes a name and posts it as is', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  const posted = []
  await override(page, '/projects/1/members', (route, req) => {
    if (req.method() !== 'POST') return route.fallback()
    posted.push(req.postDataJSON())
    return route.fulfill({ status: 201, json: { name: 'Farhana' } })
  })
  await page.goto('/projects')
  await page.getByRole('button', { name: 'Add member to Sylhet trip' }).click()
  const dialog = page.getByRole('dialog', { name: 'Add member to Sylhet trip' })
  await dialog.getByLabel('Name').fill('  Farhana ')
  await dialog.getByRole('button', { name: 'Add member' }).click()
  await expect(dialog).toBeHidden()
  expect(posted).toEqual([{ name: 'Farhana' }])
  await expect(page.getByText('Farhana added')).toBeVisible()
})
