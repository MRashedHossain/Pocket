import { test, expect } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'
import { mockApi, signIn, USER, expectNoHorizontalScroll } from './fixtures'

const ADMIN = { ...USER, role: 'admin' }

// WCAG 2.x A/AA, nothing serious or critical (as in a11y.spec.js).
async function expectAccessible(page, include) {
  let builder = new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
  if (include) builder = builder.include(include)
  const { violations } = await builder.analyze()
  const bad = violations.filter(v => v.impact === 'serious' || v.impact === 'critical')
  const summary = bad.map(v => `${v.id} (${v.impact}): ${v.help}\n  ${v.nodes.slice(0, 3).map(n => n.target.join(' ')).join('\n  ')}`)
  expect(summary, summary.join('\n')).toEqual([])
}

const pad = n => String(n).padStart(2, '0')
const USERS = Array.from({ length: 60 }, (_, i) => ({
  id: `u${pad(i + 1)}`,
  name: i === 0 ? 'Rahim Uddin' : `User ${pad(i + 1)}`,
  email: i === 0 ? 'rahim@example.com' : `user${pad(i + 1)}@example.com`,
  role: 'user',
  status: i % 10 === 9 ? 'blocked' : 'active',
  createdAt: '2026-11-01T08:00:00Z',
  lastSeenAt: new Date(Date.now() - (i + 1) * 3600e3).toISOString(),
  blocked: i % 10 === 9,
  blockedAt: i % 10 === 9 ? '2026-11-20T08:00:00Z' : null,
  blockedReason: i % 10 === 9 ? 'spam' : '',
  entryCount: i,
  resetPending: false,
}))

// The admin API on top of the read-only mock: status and search filters,
// cursor paging (50 a page), block / unblock and reset links.
const AUDIT = [
  { id: 'a1', action: 'notify', adminId: 'u02', adminName: 'Root', targetId: 'u01', targetName: 'Rahim Uddin', targetEmail: 'rahim@example.com', detail: { title: 'Hello' }, createdAt: new Date(Date.now() - 60e3).toISOString() },
  { id: 'a2', action: 'block', adminId: 'u02', adminName: 'Root', targetId: 'u10', targetName: 'User 10', targetEmail: 'user10@example.com', detail: { reason: 'spam' }, createdAt: new Date(Date.now() - 3600e3).toISOString() },
  { id: 'a3', action: 'grant_admin', adminId: null, adminName: null, targetId: 'u02', targetName: 'Root', targetEmail: 'root@example.com', detail: { source: 'ADMIN_EMAILS' }, createdAt: new Date(Date.now() - 86400e3).toISOString() },
]

async function mockAdmin(page, { me = ADMIN, mail = false } = {}) {
  const state = { users: USERS.map(u => ({ ...u })), queries: [], posts: [], bodies: [], auditQueries: [], announcements: [], announcementPolls: 0 }
  await page.route('**/api/v1/auth/me', route => route.fulfill({ json: { ...me, token: 'test-token' } }))
  await page.route('**/api/v1/admin/**', route => {
    const req = route.request()
    const url = new URL(req.url())
    const path = url.pathname.replace('/api/v1', '')
    if (path === '/admin/stats') return route.fulfill({ json: { totalUsers: 60, activeUsers: 54, blockedUsers: 6, newThisWeek: 3 } })
    if (path === '/admin/config') return route.fulfill({ json: { mail, push: false } })
    if (path === '/admin/admins') return route.fulfill({ json: [{ id: 'u02', name: 'Root', email: 'root@example.com' }] })
    if (path === '/admin/audit') {
      state.auditQueries.push(url.search)
      const action = url.searchParams.get('action')
      return route.fulfill({ json: AUDIT.filter(a => !action || a.action === action) })
    }
    if (path === '/admin/announcements' && req.method() === 'GET') {
      // Each poll moves a running announcement along; the third finishes it.
      state.announcementPolls++
      for (const a of state.announcements) {
        if (a.status === 'done') continue
        a.status = 'sending'
        a.sent = Math.min(a.total, a.sent + 20)
        if (a.sent >= a.total) a.status = 'done'
      }
      return route.fulfill({ json: state.announcements })
    }
    if (path === '/admin/announcements') {
      const b = req.postDataJSON()
      state.bodies.push(b)
      const a = { id: 'an1', ...b, status: 'queued', total: 54, sent: 0, adminName: 'Test Person', createdAt: new Date().toISOString(), finishedAt: null }
      state.announcements.unshift(a)
      return route.fulfill({ status: 202, json: a })
    }
    if (req.method() === 'GET' && path === '/admin/users') {
      state.queries.push(url.search)
      const status = url.searchParams.get('status') || 'active'
      const q = (url.searchParams.get('q') || '').toLowerCase()
      const rows = state.users
        .filter(u => status === 'all' || u.status === status)
        .filter(u => !q || u.name.toLowerCase().includes(q) || u.email.includes(q))
      const start = Number(url.searchParams.get('cursor') || 0)
      const limit = Number(url.searchParams.get('limit') || 50)
      const pageRows = rows.slice(start, start + limit)
      const headers = start + limit < rows.length ? { 'X-Next-Cursor': String(start + limit) } : {}
      return route.fulfill({ json: pageRows, headers: { ...headers, 'Access-Control-Expose-Headers': 'X-Next-Cursor' } })
    }
    state.posts.push(`${req.method()} ${path}`)
    const m = path.match(/^\/admin\/users\/(\w+)\/(block|unblock|reset-password|notifications)$/)
    const u = m && state.users.find(x => x.id === m[1])
    if (!u) return route.fulfill({ status: 404, json: { error: { code: 'not_found', message: 'Not found' } } })
    if (m[2] === 'block') Object.assign(u, { status: 'blocked', blocked: true, blockedReason: req.postDataJSON().reason })
    if (m[2] === 'unblock') Object.assign(u, { status: 'active', blocked: false, blockedReason: '' })
    if (m[2] === 'notifications') {
      state.bodies.push(req.postDataJSON())
      return route.fulfill({ status: 201, json: { id: 'n9', kind: 'admin', source: 'admin', ...req.postDataJSON() } })
    }
    if (m[2] === 'reset-password' && req.postDataJSON()?.delivery === 'email') {
      state.bodies.push(req.postDataJSON())
      return route.fulfill({ status: 201, json: { emailed: true, sentTo: 'r•••@example.com', expiresAt: new Date(Date.now() + 86400e3).toISOString() } })
    }
    if (m[2] === 'reset-password') {
      return route.fulfill({ status: 201, json: { resetUrl: '/reset-password/tok-123', expiresAt: new Date(Date.now() + 86400e3).toISOString() } })
    }
    return route.fulfill({ json: u })
  })
  return state
}

test('a non-admin has no Admin link, and /admin goes to the dashboard', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  await mockAdmin(page, { me: { ...USER, role: 'user' } })
  await page.goto('/dashboard')
  await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Admin' })).toHaveCount(0)
  await page.goto('/admin')
  await expect(page).toHaveURL(/\/dashboard$/)
})

test('an admin lists, searches, filters and pages through users', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  const state = await mockAdmin(page)
  await page.goto('/dashboard')
  await page.getByRole('link', { name: 'Admin' }).click()
  await expect(page.getByRole('heading', { name: 'Admin' })).toBeVisible()
  await expect(page.getByRole('group', { name: 'User counts' }).getByText('54')).toBeVisible()

  const rows = page.locator('tbody tr.entry-row')
  await expect(rows).toHaveCount(50)
  await page.getByRole('button', { name: 'Load more users' }).click()
  await expect(rows).toHaveCount(54)

  await page.mouse.move(0, 0) // the pointer was left over a row: check the resting colours
  await expectAccessible(page, 'main')

  // One letter is not sent; two are, once typing pauses.
  const search = page.getByLabel('Search by name or email')
  await search.fill('r')
  await expect(page.getByText('Type at least 2 characters.')).toBeVisible()
  await search.fill('rahim')
  await expect(rows).toHaveCount(1)
  await expect(rows.first()).toContainText('rahim@example.com')
  expect(state.queries.filter(s => s.includes('q=')).every(s => s.includes('q=rahim'))).toBe(true)

  await search.fill('')
  await page.getByLabel('Status').selectOption('blocked')
  await expect(rows).toHaveCount(6)
  await expect(rows.first().getByText('Blocked')).toBeVisible()
})

test('block with a reason, then undo', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  const state = await mockAdmin(page)
  await page.goto('/admin')
  const row = page.locator('tbody tr').filter({ hasText: 'Rahim Uddin' })
  await row.getByRole('button', { name: 'Block Rahim Uddin' }).click()

  const dialog = page.getByRole('alertdialog', { name: 'Block Rahim Uddin?' })
  await expect(dialog.getByRole('button', { name: 'Block' })).toBeDisabled()
  await dialog.getByLabel(/Reason/).fill('Fraud reports')
  await dialog.getByRole('button', { name: 'Block' }).click()
  await expect(dialog).toHaveCount(0)
  await expect(row.getByText('Blocked')).toBeVisible()
  expect(state.users[0].blockedReason).toBe('Fraud reports')

  await page.getByRole('button', { name: 'Undo' }).click()
  await expect(row.getByText('Active')).toBeVisible()
  expect(state.posts).toEqual(['POST /admin/users/u01/block', 'POST /admin/users/u01/unblock'])
})

test('make a reset link and copy it', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await signIn(page)
  await mockApi(page)
  await mockAdmin(page)
  await page.goto('/admin')
  await page.getByRole('button', { name: 'Reset password for Rahim Uddin' }).click()
  const dialog = page.getByRole('dialog', { name: 'Reset password for Rahim Uddin' })
  const origin = new URL(page.url()).origin
  await expect(dialog.getByLabel('Reset link')).toHaveValue(`${origin}/reset-password/tok-123`)
  await expect(dialog.getByText(/expires in 24 h/)).toBeVisible()
  await dialog.getByRole('button', { name: 'Copy' }).click()
  await expect(dialog.getByRole('button', { name: 'Copied' })).toBeVisible()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(`${origin}/reset-password/tok-123`)
  await dialog.getByRole('button', { name: 'Done' }).click()
  await expect(page.locator('tbody tr').filter({ hasText: 'Rahim Uddin' }).getByText('Must reset')).toBeVisible()
})

test('the reset page sets a password and lands on sign-in', async ({ page }) => {
  const posts = []
  await page.route('**/api/v1/auth/reset-password**', route => {
    const req = route.request()
    if (req.method() === 'GET') return route.fulfill({ json: { valid: true, email: 'r•••@example.com' } })
    posts.push(req.postDataJSON())
    return route.fulfill({ status: 204 })
  })
  await page.goto('/reset-password/tok-123')
  await expect(page.getByText('For r•••@example.com.')).toBeVisible()
  await expectAccessible(page)
  await page.getByLabel('New password').fill('brand-new-pass')
  await page.getByLabel('Type it again').fill('brand-new-pas')
  await page.getByRole('button', { name: 'Save new password' }).click()
  await expect(page.getByText('The two passwords don’t match.')).toBeVisible()
  await page.getByLabel('Type it again').fill('brand-new-pass')
  await page.getByRole('button', { name: 'Save new password' }).click()
  await expect(page).toHaveURL(/\/login$/)
  await expect(page.getByText('Password changed. Sign in with the new one')).toBeVisible()
  expect(posts).toEqual([{ token: 'tok-123', password: 'brand-new-pass' }])
})

test('a used or expired reset link says so', async ({ page }) => {
  await page.route('**/api/v1/auth/reset-password/**', route => route.fulfill({ json: { valid: false, email: '' } }))
  await page.goto('/reset-password/old')
  await expect(page.getByRole('heading', { name: 'This link doesn’t work' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Go to sign in' })).toBeVisible()
  await expectAccessible(page)
})

test('phone: the admin list fits and the More sheet links to it', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  await signIn(page)
  await mockApi(page)
  await mockAdmin(page)
  await page.goto('/dashboard')
  await page.getByRole('button', { name: 'More' }).click()
  await page.getByRole('dialog', { name: 'More' }).getByRole('link', { name: 'Admin' }).click()
  await expect(page.getByRole('heading', { name: 'Admin' })).toBeVisible()
  await expect(page.locator('tbody tr.entry-row')).toHaveCount(50)
  await expectNoHorizontalScroll(page, expect)
  // Each row keeps its actions in reach.
  await expect(page.getByRole('button', { name: 'Block Rahim Uddin' })).toBeVisible()
})

test('an admin messages a user, with a live preview', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  const state = await mockAdmin(page)
  await page.goto('/admin')
  await page.getByRole('button', { name: 'Message Rahim Uddin' }).click()
  const dialog = page.getByRole('dialog', { name: 'Message Rahim Uddin' })
  await expect(dialog.getByRole('button', { name: 'Send' })).toBeDisabled()
  await dialog.getByLabel('Title').fill('Scheduled maintenance')
  await dialog.getByLabel('Message').fill('Offline for 10 minutes tonight.')
  await dialog.getByLabel('Opens').selectOption('/settings')
  const preview = dialog.getByRole('group', { name: 'Preview' })
  await expect(preview.getByText('From Pocket')).toBeVisible()
  await expect(preview.getByText('Scheduled maintenance')).toBeVisible()
  await expect(preview.getByText('opens Settings')).toBeVisible()
  await expectAccessible(page, '[role="dialog"]')
  await dialog.getByRole('button', { name: 'Send' }).click()
  await expect(page.getByText('Sent to Rahim Uddin')).toBeVisible()
  await expect(dialog).toHaveCount(0)
  expect(state.bodies).toEqual([{ title: 'Scheduled maintenance', body: 'Offline for 10 minutes tonight.', link: '/settings' }])
  // Blocked users can't read messages, so they get no Message button.
  await page.getByLabel('Status').selectOption('blocked')
  await expect(page.locator('tbody tr.entry-row')).toHaveCount(6)
  await expect(page.getByRole('button', { name: /^Message / })).toHaveCount(0)
})

test('with email set up, a reset link can be emailed instead of copied', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  const state = await mockAdmin(page, { mail: true })
  await page.goto('/admin')
  await page.getByRole('button', { name: 'Reset password for Rahim Uddin' }).click()
  const dialog = page.getByRole('dialog', { name: 'Reset password for Rahim Uddin' })
  await dialog.getByRole('button', { name: 'Email it to Rahim Uddin' }).click()
  await expect(dialog.getByText(/Sent to r•••@example.com/)).toBeVisible()
  await expect(dialog.getByLabel('Reset link')).toHaveCount(0)
  expect(state.bodies).toEqual([{ delivery: 'email' }])
  await dialog.getByRole('button', { name: 'Done' }).click()
  await expect(page.locator('tbody tr').filter({ hasText: 'Rahim Uddin' }).getByText('Must reset')).toBeVisible()
})

test('the audit log lists admin actions and filters them', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  const state = await mockAdmin(page)
  await page.goto('/admin')
  await page.getByRole('navigation', { name: 'Admin' }).getByRole('link', { name: 'Audit log' }).click()
  await expect(page).toHaveURL(/\/admin\/audit$/)
  const rows = page.locator('tbody tr.entry-row')
  await expect(rows).toHaveCount(3)
  await expect(rows.first()).toContainText('“Hello”')
  await expect(rows.nth(2)).toContainText('System')
  await page.mouse.move(0, 0)
  await expectAccessible(page, 'main')
  await page.getByLabel('Action').selectOption('block')
  await expect(rows).toHaveCount(1)
  await expect(rows.first()).toContainText('Reason: spam')
  await page.getByLabel('By admin').selectOption('u02')
  await expect.poll(() => state.auditQueries.at(-1)).toBe('?adminId=u02&action=block')
})

test('an announcement goes out with progress', async ({ page }) => {
  await signIn(page)
  await mockApi(page)
  const state = await mockAdmin(page)
  await page.goto('/admin/announcements')
  await expect(page.getByText('No announcements yet.')).toBeVisible()
  await page.getByLabel('Title').fill('New: import budgets')
  await page.getByLabel('Message').fill('Copy last month’s budgets in one tap.')
  await page.getByLabel('Opens').selectOption('/budgets')
  await page.getByRole('button', { name: 'Send to everyone' }).click()
  const confirm = page.getByRole('alertdialog', { name: 'Send to everyone?' })
  await expect(confirm.getByText(/54 active users/)).toBeVisible()
  await confirm.getByRole('button', { name: 'Send' }).click()
  await expect(page.getByText('Announcement queued')).toBeVisible()
  expect(state.bodies).toEqual([{ title: 'New: import budgets', body: 'Copy last month’s budgets in one tap.', link: '/budgets' }])
  // The list polls while it sends, then shows it as sent.
  const bar = page.getByRole('progressbar', { name: 'New: import budgets progress' })
  await expect(bar).toBeVisible()
  await expect(page.getByText('54 of 54 users')).toBeVisible({ timeout: 10000 })
  await expect(page.locator('.announce-item').getByText('Sent', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Send to everyone' })).toBeDisabled() // the form is empty again
  await expectAccessible(page, 'main')
})

test('phone: audit and announcements fit', async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 })
  await signIn(page)
  await mockApi(page)
  await mockAdmin(page)
  for (const path of ['/admin/audit', '/admin/announcements']) {
    await page.goto(path)
    await expect(page.getByRole('heading', { name: 'Admin' })).toBeVisible()
    await expectNoHorizontalScroll(page, expect)
  }
})
