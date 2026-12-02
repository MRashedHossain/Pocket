# Pocket: notifications and admin dashboard

Plan for two features:

- **Notification system.** In-app notifications with a bell and unread count, raised by the system (budget over limit, IOU due) and by admins. Optional Web Push to the installed PWA.
- **Admin dashboard.**
  - Paginated list of active users.
  - Block, unblock and reset password for a user.
  - Push a notification to a user.

Phases are ordered by dependency. Each phase can ship on its own. Phase 1 has no visible feature; it is the base the rest needs.

## Decisions to confirm before starting

| # | Question | Proposed default |
|---|---|---|
| D1 | What counts as an "active" user? | Not blocked, and seen in the last 30 days (`last_seen_at`). The list can also filter: All / Active / Inactive / Blocked. |
| D2 | How does the first admin get created? | `ADMIN_EMAILS` env var. At start, matching accounts get `role = admin`. No admin can be created from the UI. |
| D3 | How does a password reset reach the user? There is no email sending today. | The admin gets a one-time reset link, valid for 24 h, and passes it on themselves (chat or phone). Email delivery is optional, in Phase 6. |
| D4 | What does a blocked user see? | Login and every API call return `403 account_blocked`, with the message "This account has been blocked. Contact support." All their sessions end at once. |
| D5 | How are notifications delivered? | In-app first: the client polls the unread count every 60 s and when the tab regains focus. Web Push is Phase 5 and opt-in per device. No WebSocket or SSE for now. |
| D6 | Can an admin see a user's financial data? | No. Admin endpoints return account metadata only: name, email, created, last seen, status, counts. |

---

## Phase 1: Roles, account status and audit log (foundation)

**Goal:** the server knows who is an admin and who is blocked, and records every admin action.

### 1.1 Schema
**Files:**
- `backend/migrations/00002_admin_foundation.sql`
- `backend/internal/models/user.go`

- [x] `users.role` is `varchar(16) NOT NULL DEFAULT 'user'`, with `CHECK (role IN ('user','admin'))`.
- [x] Add `users.blocked_at timestamptz NULL` and `users.blocked_reason text NOT NULL DEFAULT ''`.
- [x] Add `users.last_seen_at timestamptz NULL`.
  - Index it as `(last_seen_at DESC, id)` for the "active" list.
- [x] New table `admin_audit`:
  - Columns: `id`, `admin_id`, `action`, `target_user_id`, `detail jsonb`, `created_at`.
  - Index on `(target_user_id, created_at DESC)`.
  - `action` is one of `block`, `unblock`, `reset_password`, `notify`, `grant_admin`.
- [x] Model fields: `Role`, `BlockedAt *time.Time`, `BlockedReason`, `LastSeenAt *time.Time`.
  - None of them are in JSON by default. `/auth/me` adds `role` explicitly.

### 1.2 Auth changes
**Files:**
- `backend/internal/middleware/auth.go`
- `backend/internal/handlers/auth.go`

- [x] `loadUser` also selects `role`, `blocked_at` and `last_seen_at`. The cached row carries them.
- [x] `Auth` returns **403** `account_blocked` when `blocked_at` is set.
  - This is a 403, not a 401. Otherwise the client would treat it as an expired session and loop back to login.
- [x] Login checks the block after the password check, so the response doesn't reveal which emails are blocked to someone without the password.
  - Blocked: 403 `account_blocked`.
  - Wrong password: 401, same as today.
- [x] `last_seen_at` is updated in the background at most once per 5 minutes per user:
  - The cached row is compared in memory.
  - Then one `UPDATE … WHERE last_seen_at IS NULL OR last_seen_at < now() - interval '5 min'`.
  - So a busy user costs one write per 5 minutes, not one per request.
- [x] `GET /auth/me` returns `role`.

### 1.3 Admin guard and bootstrap
**Files:**
- `backend/internal/middleware/admin.go` (new)
- `backend/internal/config/config.go`
- `backend/internal/db/migrate.go`

- [x] `RequireAdmin()` runs after `Auth`. It returns **404** (not 403) for non-admins, so the admin API isn't discoverable.
- [x] `ADMIN_EMAILS` (comma-separated) is checked on every start, after migrations.
  - Matching users are promoted, and each promotion is written to `admin_audit` as `grant_admin`, with a null `admin_id` meaning "system".
  - Removing an email from the list does **not** demote the account. Demotion is a manual SQL step, documented in `docs/ADMIN.md`.
- [x] Router: add a `v1.Group("/admin")` with `Auth`, then `RequireAdmin`, then its own rate limit (`ADMIN_RATE_PER_MIN`, default 120).
  - **No `ResponseCache`:** admin data changes from other users' actions.

### 1.4 Tests
- [x] A non-admin gets 404 on `/api/v1/admin/*`. An admin gets 200.
- [x] A blocked user:
  - gets 403 `account_blocked` on every protected route and on login with the right password;
  - gets 401 with a wrong password;
  - is still blocked with the user cache on, after the block is applied.
- [x] `last_seen_at` changes after a request, and 50 requests in a row write it once. Use `CountQueries` from the perf tests.
- [x] `ADMIN_EMAILS` promotes the account on start and writes an audit row. Running it twice does nothing new.

**Done when:**
- Roles and blocking are enforced server-side.
- All existing tests still pass.
- `docs/API.md` documents `account_blocked` and `role`.

---

## Phase 2: Notification system (in-app)

**Goal:** a user sees notifications in a bell menu with an unread badge. The system raises them for budget and IOU events.

### 2.1 Schema and model
**Files:**
- `backend/migrations/00003_notifications.sql`
- `backend/internal/models/notification.go`

- [x] Table `notifications` has these columns:
  - `id`
  - `user_id` (FK, cascades on user delete)
  - `kind` (`budget_over`, `budget_near`, `iou_due`, `iou_overdue`, `admin`)
  - `title` (max 120)
  - `body` (max 1000)
  - `link` (an app path like `/budgets`, nullable)
  - `source` (`system` or `admin`)
  - `sender_id` (nullable)
  - `dedupe_key` (nullable)
  - `created_at`
  - `read_at` (nullable)
- [x] Indexes:
  - `(user_id, created_at DESC, id)` for the list;
  - a partial index on `(user_id) WHERE read_at IS NULL` for the unread count;
  - `UNIQUE (user_id, dedupe_key)` so a system event is raised once. For example, `budget_over:2026-12:Food` is raised once per month and category.
- [x] Retention: a daily job deletes read notifications older than 90 days and any notification older than 1 year.

### 2.2 Service
**File:** `backend/internal/notify/notify.go` (new package)

- [x] `notify.Send(ctx, db, Notification) error` inserts with `ON CONFLICT (user_id, dedupe_key) DO NOTHING`.
  - Later phases hook push delivery in here, through a small `Deliverer` interface (no-op by default).
- [x] Validation:
  - Title and body are trimmed and must not be empty.
  - `link` must start with `/` and must not start with `//`, so it can't redirect to another site.
- [x] Notifications are plain text. The client renders them as text, never as HTML.

### 2.3 System producers
- [x] **Budget over limit / near limit (≥ 90 %):** checked after creating or updating an expense, in the same handler, after commit.
  - It is one query: the budget for that category and month, plus the sum of spending.
  - Dedupe keys are `budget_over:<month>:<category>` and `budget_near:<month>:<category>`.
- [x] **IOU due tomorrow / overdue:** a daily job in the server process, started from `main.go` and stopped on shutdown.
  - It runs at `NOTIFY_DAILY_AT` (default `09:00`) in `APP_TIMEZONE` (default `Asia/Dhaka`).
  - Dedupe keys are `iou_due:<debtId>:<due>` and `iou_overdue:<debtId>:<due>`.
  - A Postgres advisory lock means only one instance sends, if more than one is running.
- [x] Users can turn each kind on or off in Settings:
  - New `user_settings.notify_budget` and `notify_iou`, both bool, default true.
  - Producers check these before sending.

### 2.4 API
**File:** `backend/internal/handlers/notification.go`, mounted with `Auth` only (no `ResponseCache`)

| Method | Path | Notes |
|---|---|---|
| GET | `/notifications?limit=&cursor=&unread=1` | Cursor pagination on `(created_at, id)` with `X-Next-Cursor`, like `/debts` |
| GET | `/notifications/unread-count` | `{ "count": n }`. Cheap: uses the partial index |
| POST | `/notifications/{id}/read` | `204`. Idempotent. Another user's id returns 404 |
| POST | `/notifications/read-all` | `204` |
| DELETE | `/notifications/{id}` | `204` |

- [x] The notification routes must not be served from the response cache: an admin writing to user B must show up for B without waiting for B's cache.
- [x] In `frontend/src/api/client.js`, add `/notifications` to `UNCACHED`, for the same reason.

### 2.5 Frontend
**Files:**
- `src/components/NotificationBell.jsx`
- `src/lib/useNotifications.js`
- `Sidebar.jsx`
- `Layout.jsx`
- `Settings.jsx`

- [x] A bell in the sidebar header (desktop) and the mobile top bar, with an unread badge.
  - Accessibility: `aria-label="Notifications, 3 unread"`.
- [x] `useNotifications` polls `unread-count` every 60 s while the tab is visible, and immediately on `visibilitychange` and `focus`. It stops when signed out.
- [x] Clicking the bell opens a panel:
  - It uses the shared `Modal` as a sheet on phones, and a popover on desktop.
  - It shows the latest notifications through `usePagedList`, with "Mark all read" and a "Load more" button.
  - Clicking an item marks it read and navigates to its `link`.
- [x] Empty state: "You're all caught up".
- [x] Settings gets a "Notifications" card with the budget and IOU toggles.

### 2.6 Tests
- [x] Backend:
  - Over-limit spending raises exactly one `budget_over` per month and category, even after more expenses.
  - Turning the setting off raises nothing.
  - The IOU job with a fake clock raises due and overdue once each.
  - The list paginates.
  - One user can't read or modify another user's notification (404).
  - The unread count matches.
  - A `//evil.com` link is rejected.
- [x] Unit: the bell badge, mark-read, and polling pausing when hidden (fake timers plus `document.visibilityState`).
- [x] e2e: the bell shows a count, opening it lists notifications, "Mark all read" clears the badge, and there are no axe violations in the panel.

**Done when:** logging an expense over budget shows a bell badge within 60 s, without a reload, and every test above passes.

**Status: done (Phases 1 and 2).** Deviations from the text above:
- `last_seen_at` is written inline, not in a goroutine: one guarded `UPDATE … WHERE last_seen_at IS NULL OR last_seen_at < now() - 5 min`, so at most one write per user per 5 minutes and no goroutine leaks in tests.
- On phones the bell lives on the "More" tab (badge) and as the first item of the More sheet; there is no mobile top bar to put it in. On desktop it is a sidebar item.
- The panel is a `Modal` on every width (bottom sheet on phones), not a dropdown.
- `GET /admin/stats` shipped in Phase 1 so the admin group has a route to test; it is not cached server-side yet (Phase 3).

---

## Phase 3: Admin dashboard, user list

**Goal:** an admin sees who uses Pocket, with search, filters and pagination.

### 3.1 API
**File:** `backend/internal/handlers/admin.go`

- [x] `GET /admin/users?status=active|inactive|blocked|all&q=&limit=&cursor=`
  - The default `status` is `active` (D1: not blocked, seen in the last 30 days, set by `ACTIVE_DAYS`).
  - `q` matches name or email case-insensitively (`ILIKE`, escaping `%` and `_`) and must be at least 2 characters.
  - Sorted by `last_seen_at DESC NULLS LAST, id`, with keyset pagination through `cursorSpec` and the `X-Next-Cursor` header. The default limit is 50 and the maximum 200.
  - Each item: `{ id, name, email, role, createdAt, lastSeenAt, blocked, blockedAt, blockedReason, entryCount }`.
    - `entryCount` is the number of expenses plus income entries, from one grouped subquery, not a query per row.
- [x] `GET /admin/stats`: `{ totalUsers, activeUsers, blockedUsers, newThisWeek }`. Cached server-side for 60 s.
- [x] `GET /admin/users/{id}`: the same fields, plus the last 20 `admin_audit` rows for that user.
- [x] D6: none of these return amounts, notes or categories.

### 3.2 Frontend
**Files:**
- `src/pages/admin/AdminUsers.jsx` (lazy route `/admin`)
- `App.jsx`
- `Sidebar.jsx`
- `AuthContext.jsx`

- [x] The route renders only when `user.role === 'admin'`; anyone else is redirected to `/dashboard`. The server check is the real guard, this one just hides the page.
- [x] An "Admin" link appears in the sidebar and in the "More" sheet, for admins only.
- [x] Page layout:
  - Stat cards from `/admin/stats`.
  - A search box, debounced 300 ms.
  - A status filter (Active / Inactive / Blocked / All).
  - A table with Name, Email, Last seen ("3 h ago" plus the full date in a title), Joined, Status chip and Actions.
  - "Load more" through `usePagedList`.
  - Rows use `RowActions` (filled in by Phase 4).
- [x] The mobile layout follows the two-line `.entry-row` pattern. The table must not scroll sideways at 375 px.

### 3.3 Tests
- [x] Backend:
  - Each status filter returns the right users.
  - Search matches name and email, and `%` is treated literally.
  - Pagination returns every user exactly once across pages.
  - The number of queries is constant whatever the number of users (`CountQueries`).
  - A non-admin gets 404.
- [x] e2e, with a mocked API: a non-admin doesn't see the link and `/admin` redirects; an admin sees the list, the search and status filters update it, Load more appends rows, and axe and the viewport checks pass.

**Done when:** an admin can find any user by email in two keystrokes plus a wait, and page through 1,000 seeded users.

---

## Phase 4: Admin actions, block and reset password

**Goal:** an admin can block or unblock an account and give a user a way back in.

### 4.1 Block / unblock
**API:** `POST /admin/users/{id}/block {reason}` and `POST /admin/users/{id}/unblock`

- [x] Block, in one transaction:
  - set `blocked_at`, `blocked_reason` (required, max 200), and `token_version + 1`;
  - write an audit row;
  - after commit, call `ForgetUser(id)` and `cache.BustUser(id)`, so it takes effect at once on this instance (and within `CACHE_TTL_SECONDS` on others).
- [x] Guards:
  - an admin cannot block themselves or another admin (409);
  - blocking an already blocked user returns 200 with no change (idempotent);
  - an unknown id returns 404.
- [x] Unblock clears both fields and writes an audit row. It does not restore old sessions; the user signs in again.
- [x] The frontend uses `ConfirmDialog` with a required reason field. The row's status chip updates, and a toast offers Undo for block.

### 4.2 Reset password (D3: one-time link)
**Schema:** `backend/migrations/00004_password_resets.sql`. Table `password_resets` with columns:
- `id`
- `user_id`
- `token_hash` (sha256, unique)
- `created_by` (admin id)
- `expires_at`
- `used_at`
- `created_at`

**API:**
- `POST /admin/users/{id}/reset-password`
  - It creates a random 32-byte token and stores only its hash.
  - It returns `{ resetUrl, expiresAt }`, and the plain token is never stored.
  - Making a new link invalidates the user's earlier unused ones.
  - It writes an audit row. The audit row never contains the token.
- `GET /auth/reset-password/{token}` (public, IP rate-limited) returns `{ valid, email }`, with the email masked (`n•••@pocket.app`).
- `POST /auth/reset-password {token, password}` (public, IP rate-limited), in one transaction:
  - it checks the token is unused, unexpired and not for a blocked user;
  - it sets the new bcrypt hash, sets `used_at`, and bumps `token_version`, which ends every session;
  - it returns 204.
  - An invalid or used token gets the same 400 `invalid_token` in every case.

**Frontend:**
- [x] Admin: a "Reset password" action opens a modal showing the link once, with a Copy button and "expires in 24 h", plus a reminder to send it privately.
- [x] Public `/reset-password/:token` page (lazy, works signed out): new password, confirm, submit, then go to `/login` with a toast "Password changed. Sign in with the new one".
- [x] Optional: an admin sees `must reset` on the row until the link is used.

### 4.3 Tests
- [x] Block:
  - all of the user's tokens get 403 at once, even with the user cache on;
  - login returns 403;
  - unblock and log in again works;
  - self-block and admin-block return 409;
  - an audit row is written each time.
- [x] Reset:
  - a link works once; the second use returns 400;
  - an expired link (fake clock) returns 400;
  - a new link kills the old one;
  - the old password fails and the new one works;
  - old sessions get 401;
  - the token is not in the DB in plain text or in the audit log;
  - the rate limit returns 429.
- [x] e2e:
  - block with a reason, see the chip change, undo;
  - make a reset link and copy it;
  - open the reset page, set a password, land on login.

**Done when:** an admin can lock out an abusive account in under 10 seconds, and a user who forgot their password can get back in without anyone ever seeing that password.

**Status: done (Phases 3 and 4).** Deviations from the text above:
- Auth now checks "blocked" before the token version. Block bumps `token_version` (so unblock doesn't revive old sessions), and without the reorder those old tokens would get 401 instead of the 403 `account_blocked` this phase asks for.
- Each user row also has `status` (`active` / `inactive` / `blocked`, computed with `ACTIVE_DAYS` on the server) and `resetPending` (the "must reset" chip), so the client never guesses the cut-off.
- `/admin/stats` is cached for 60 s only when `CACHE_TTL_SECONDS` > 0, like every other server cache; block, unblock and reset clear it.
- The block dialog is its own `Modal` (with the required reason field), since `ConfirmDialog` has no inputs.
- New optional `PUBLIC_URL`: when set, `resetUrl` is absolute; otherwise it is a path and the web app adds its origin.
- `GET /auth/reset-password/{token}` answers `200 {valid:false}` (not 400) for a bad link, so the page can explain without an error path; `POST` returns 400 `invalid_token` as planned.
- Login, register and `PATCH /auth/me` now include `role` in `user`, so the Admin link appears right after signing in.
- The "1,000 seeded users" check is covered by the keyset/paging and constant-query tests (31 and 61 users) rather than a 1,000-row fixture.

---

## Phase 5: Admin push notification and Web Push delivery

**Goal:** an admin sends a message to one user. It appears in the user's bell and, if they allowed it, as a system notification on their device.

### 5.1 Admin to user message
**API:** `POST /admin/users/{id}/notifications {title, body, link?}`

- [x] It calls `notify.Send` with `kind=admin`, `source=admin`, `sender_id=<admin>`.
  - Limits: title 120, body 1000 characters.
  - It writes an audit row with the title.
- [x] Per-admin rate limit: 30 per minute and 300 per day. Over the limit returns 429.
- [x] Sending to a blocked user returns 409. They can't read it anyway.
- [x] Frontend: a "Send notification" action opens a modal with title, message and an optional link (a select of app pages, not free text).
  - It shows a live preview of how the bell item will look.
  - It confirms with a toast "Sent to Nayeem".
- [x] In the user's bell, admin messages carry a "From Pocket" label and a distinct icon, so they don't look like system alerts.

### 5.2 Web Push (opt-in)
**Backend:**
- `backend/internal/notify/webpush.go`, using `github.com/SherClockHolmes/webpush-go`. Check that it builds with Go 1.25 before adding it.
- Migration `00005_push_subscriptions.sql`.

- [x] Table `push_subscriptions` with columns:
  - `id`
  - `user_id`
  - `endpoint` (unique)
  - `p256dh`
  - `auth`
  - `user_agent`
  - `created_at`
  - `last_used_at`
- [x] Config:
  - `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` and `VAPID_SUBJECT` (`mailto:` or a URL).
  - Push is disabled when they are empty, so in-app still works.
  - A `make vapid` target generates a key pair.
- [x] API:
  - `GET /push/public-key`
  - `POST /push/subscriptions {endpoint, keys}` (upsert by endpoint)
  - `DELETE /push/subscriptions` with `{endpoint}`
  - Logout removes that device's subscription.
- [x] The `Deliverer` from Phase 2:
  - sends asynchronously through a bounded worker pool (buffer 1000; when full, it drops and logs);
  - sends a payload of `{title, body, link, id}` with TTL 24 h;
  - deletes the subscription on a 404 or 410 from the push service.
  - In-app storage stays the source of truth; push is best-effort.
- [x] Which kinds go to push: `admin` always, system kinds only if the user turned them on (new setting `push_system`, default off).

**Frontend:**
- `public/sw.js`, `src/lib/push.js`, `Settings.jsx`.

- [x] `sw.js`:
  - A `push` event calls `showNotification(title, {body, icon: '/pwa-192.png', badge, data: {link}, tag: id})`.
  - A `notificationclick` event focuses an open tab or opens `link`.
  - Bump the `CACHE` version.
- [x] Settings → Notifications → "Notify me on this device":
  - It asks for permission only on this click, never on page load.
  - It subscribes with the VAPID key and POSTs the subscription.
  - It shows the state: on, off, blocked by the browser, or not supported (iOS Safari only supports push in the installed PWA; say so).

### 5.3 Tests
- [x] Backend:
  - an admin message creates a notification for the target only;
  - non-admins get 404;
  - over-limit returns 429;
  - a blocked target returns 409;
  - the Deliverer is called with the right payload (fake Deliverer);
  - a 410 from a fake push server (an `httptest` server) removes the subscription;
  - a full queue doesn't block the request.
- [x] Unit: `push.js` handles each permission state (denied, unsupported, granted) with mocked `Notification` and `PushManager`.
- [x] e2e:
  - an admin sends a message, and in the user's session the bell shows it with the "From Pocket" label (mocked API);
  - the service worker's `push` handler shows a notification. Test it in Playwright with `context.grantPermissions(['notifications'])` and by dispatching a push event through the service worker.

**Done when:** with VAPID keys set, a message sent from the admin dashboard pops up on the user's installed PWA. Without keys, the same message still appears in their bell.

**Status: done (Phase 5).** Deviations from the text above:
- `notify.Send` is now `Store` (inside the caller's transaction) + `Deliver` (after commit), so the admin message, its audit row and the notification commit together and nothing is pushed for a rolled-back write. The daily IOU job now returns its rows and pushes them too.
- The daily cap of 300 is counted from `admin_audit`, so it holds across restarts and servers; the 30/min cap is the in-memory limiter, shared with announcements.
- The row action is labelled **Message** (blocked users have none). The modal's link is a select of app pages and the preview is the real bell markup.
- Push subscriptions are upserted by endpoint, so a shared browser moves to whoever subscribed last. The browser unsubscribes too on sign-out.
- `make vapid` runs `go run ./cmd/vapid`. Config refuses one key without the other, and keys without a `mailto:`/`https://` subject.
- The service-worker push test runs in full Chromium (`channel: 'chromium'`): the default headless shell always denies the notification permission. It delivers the push through CDP (`ServiceWorker.deliverPushMessage`).
- Real subscription from Settings can't be e2e-tested headless (no push service); `push.js` is covered by unit tests with a fake `PushManager`, and the server side by an `httptest` push service.

---

## Phase 6: Hardening and ops (optional / follow-ups)

- [x] Optional email delivery of reset links:
  - an SMTP config (`SMTP_URL`) and a `Mailer` interface;
  - the admin chooses "Email the link" or "Copy link".
- [x] An admin audit log page: `/admin/audit`, paginated, filterable by admin and action.
- [x] Bulk notifications ("announce to all active users") through a background job with progress, rate-limited by the push services. Treat it as a separate feature with its own review.
- [x] Metrics: counters for notifications sent, push failures and the queue drop count, logged through slog every hour.
- [x] Docs:
  - `docs/ADMIN.md`: bootstrap, demotion SQL, what admins can and cannot see, and how to handle a reset request.
  - `docs/API.md`: the admin, notification and push sections.
- [x] Privacy review: confirm D6 holds for every admin endpoint (a test that admin JSON never has `amount` or `note` keys).

**Status: done (Phase 6).** Notes:
- Email: `SMTP_URL` (`smtp://` with STARTTLS or `smtps://`, `?from=`), requires `PUBLIC_URL`. An emailed link is never returned to the admin; if the send fails the link is withdrawn (`502 mail_failed`). The dialog offers "Copy link" / "Email it" only when `GET /admin/config` says mail is on.
- Audit page: `/admin/audit` with admin and action filters (`GET /admin/audit`, `GET /admin/admins`), tabs Users / Audit log / Announcements.
- Announcements were built here rather than split out: `announcements` table (migration 00006), one at a time, batches of 500 with a 2 s pause, progress polled every 2 s, resumed after a restart, deduplicated by `announce:<id>`. Recipients are users active at send time.
- Metrics: `notify.Stats` counters logged hourly (and at shutdown) as `notify: metrics`.
- Docs: `docs/ADMIN.md` (new) and the admin, notification and push sections of `docs/API.md`.
- Privacy: `TestAdminJSONNeverCarriesFinancialData` walks every admin GET (and block/unblock responses) for amount/note/category/limit/balance keys and a known note's text.

---

## Cross-cutting rules

- Every admin write goes through one transaction plus an audit row. No admin action happens without a record.
- An admin action on user B must invalidate B's server cache (`ForgetUser` + `cache.BustUser`), because the current caches only clear on a user's own writes.
- Notification and admin endpoints are never served from either cache (the server `ResponseCache` or the client `UNCACHED` list).
- New tables come from goose migrations (`backend/migrations/0000N_*.sql`), never from AutoMigrate alone. Never edit a migration that has shipped.
- Every new list endpoint uses the existing cursor pagination (`parsePage`, `X-Next-Cursor`) and `usePagedList` on the client.
- Every new screen passes the existing axe and viewport e2e checks (375 / 900 / 1280).
- All phases keep `make test` green: `go vet`, backend tests, ESLint, Vitest and Playwright.

## Tracking

- One GitHub issue per numbered section, for example "2.3 System producers". Label each with `phase-1` … `phase-6` and with `backend`, `frontend` or `ops`.
- Tick the checkboxes in this file as PRs merge.
