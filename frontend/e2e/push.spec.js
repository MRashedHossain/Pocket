import { test, expect } from '@playwright/test'
import { mockApi, signIn } from './fixtures'

// Settings → Notifications → "Notify me on this device". The service
// worker's push handler is tested in sw-push.spec.js.

test('settings offer push on this device without asking on load', async ({ page }) => {
  // Count permission prompts: the page must not ask until the box is ticked.
  await page.addInitScript(() => {
    window.__asked = 0
    const real = Notification.requestPermission.bind(Notification)
    Notification.requestPermission = (...a) => { window.__asked++; return real(...a) }
  })
  await signIn(page)
  await mockApi(page)
  await page.route('**/api/v1/push/public-key', route => route.fulfill({ json: { enabled: true, key: 'BEl62iUYgUivxIkv69yViEuiBIa-Ib9-SkvMeAtA3LFgDzkrxZJjSgSnfckjBJuBkr3qBUYIHBQFLXYp5Nksh8U' } }))
  await page.goto('/settings')
  const box = page.getByLabel('Notify me on this device')
  await expect(box).toBeVisible()
  await expect(box).not.toBeChecked()
  expect(await page.evaluate(() => window.__asked)).toBe(0)
  // The system-alerts switch appears only once this device is on.
  await expect(page.getByLabel('Also send budget and IOU alerts to my devices')).toHaveCount(0)
})

test('settings hide push when the server has no keys', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  await page.route('**/api/v1/push/public-key', route => route.fulfill({ json: { enabled: false, key: '' } }))
  await page.goto('/settings')
  await expect(page.getByLabel('When an IOU is due tomorrow or overdue')).toBeVisible()
  await expect(page.getByLabel('Notify me on this device')).toHaveCount(0)
})
