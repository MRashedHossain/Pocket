import { test, expect } from '@playwright/test'

// The service worker's push handler, driven through the Chrome DevTools
// Protocol: register /sw.js, deliver a push message to it, and read back the
// notification it showed. Runs in full Chromium: the default headless shell
// always denies the notification permission.
test.use({ channel: 'chromium' })

test('a push message shows a notification with its link', async ({ page, context, baseURL }) => {
  await context.grantPermissions(['notifications'], { origin: baseURL })
  await page.goto('/login')
  await page.evaluate(async () => {
    await navigator.serviceWorker.register('/sw.js')
    await navigator.serviceWorker.ready
  })

  const cdp = await context.newCDPSession(page)
  const registrations = []
  cdp.on('ServiceWorker.workerRegistrationUpdated', e => registrations.push(...e.registrations))
  await cdp.send('ServiceWorker.enable')
  await expect.poll(() => registrations.find(r => r.scopeURL.startsWith(baseURL) && !r.isDeleted)).toBeTruthy()
  const { registrationId } = registrations.find(r => r.scopeURL.startsWith(baseURL) && !r.isDeleted)

  await cdp.send('ServiceWorker.deliverPushMessage', {
    origin: new URL(baseURL).origin,
    registrationId,
    data: JSON.stringify({ id: 'n42', title: 'Scheduled maintenance', body: 'Offline for 10 minutes tonight.', link: '/settings' }),
  })
  const shown = () => page.evaluate(async () => {
    const reg = await navigator.serviceWorker.ready
    return (await reg.getNotifications()).map(n => ({ title: n.title, body: n.body, tag: n.tag, link: n.data?.link }))
  })
  await expect.poll(shown).toEqual([{ title: 'Scheduled maintenance', body: 'Offline for 10 minutes tonight.', tag: 'n42', link: '/settings' }])

  // A link that leaves the app is replaced with the dashboard.
  await cdp.send('ServiceWorker.deliverPushMessage', {
    origin: new URL(baseURL).origin,
    registrationId,
    data: JSON.stringify({ id: 'n43', title: 'Hi', body: 'x', link: '//evil.example' }),
  })
  await expect.poll(async () => (await shown()).find(n => n.tag === 'n43')?.link).toBe('/dashboard')
})
