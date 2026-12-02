# Pocket API

REST API for **Pocket**, a personal/household expense tracker.
Derived from the UI/UX design in `references/design/`.

## Conventions

- Base path: `/api/v1`
- Format: JSON request/response bodies, `Content-Type: application/json`
- Auth: `Authorization: Bearer <token>` on every endpoint except `POST /auth/register`,
  `POST /auth/login` and `GET /healthz`. See [Tokens](#tokens).
- Same origin: the web app and the API are served from one host, so browsers need no
  CORS. Other origins are allowed only when listed in `CORS_ORIGINS`
  (comma-separated, e.g. `https://app.example.com`; no wildcards). Empty (default)
  sends no CORS headers at all.
- Request IDs: every response has an `X-Request-ID` header. A sane incoming
  `X-Request-ID` (8–64 of `A-Z a-z 0-9 . _ -`) is kept, otherwise one is generated.
  The server's log lines for that request (access log, database errors) carry the
  same `request_id`, so quote it when reporting a `500`.
- Dates: `YYYY-MM-DD` (ISO 8601, no time component); server sets `date` on create unless stated otherwise
- Month keys: `YYYY-MM`, used for filtering by month
- Money: integer, major currency unit (e.g. BDT Taka, no decimals). Currency symbol is a display-only user setting (`settings.currencySymbol`, default `৳`)
- IDs: opaque strings, server-generated
- `PATCH` is always partial — only supplied fields are updated
- Pagination (cursor): `GET /debts`, `GET /projects` and `GET /budgets` without
  `month` accept `?limit=` (default 50, max 200; over 200 is capped, `0`/non-numbers
  are `400`) and `?cursor=`. The body is still a plain array. When more rows exist the
  response has an `X-Next-Cursor` header (exposed to allowed CORS origins); pass its value back as
  `?cursor=` for the next page. No header means last page. A cursor is opaque; a
  malformed one is `400`. Other lists (expenses and income per month, categories,
  accounts, budgets for one month) are bounded and return everything.
- Compression: responses are gzipped when the client sends `Accept-Encoding: gzip`
  and the body is text, JSON, JS, CSS or SVG. Images, fonts, `204`, `304` and `206`
  responses are never encoded.
- Caching: every authenticated `GET` is cached in-memory per user (keyed by full
  request URI) for `CACHE_TTL_SECONDS` (default 30, `0` disables). The cache for a
  user is wiped on that user's next successful write, so you always see your own
  changes immediately; the TTL only bounds staleness for data changed by others
  (e.g. shared projects). The web client additionally caches `GET`s (except
  `/auth/*`) for 45 s and clears that on any write it makes. Worst case, a change
  made on another device or by another project member shows up after 75 s
  (45 s client + 30 s server) unless the page is reloaded.
- Errors:

```json
{ "error": { "code": "validation_error", "message": "Enter an amount greater than zero." } }
```

- Every error, including an unknown `/api/...` path (`404 not_found`), uses that envelope.
  Validation messages name the JSON field: `"amount is required"`,
  `"email must be a valid email address"`, `"kind must be one of: lent borrowed"`,
  `"Request body is required"`.
- A database failure is `500 server_error`. A write never answers `201`/`200` unless it was stored.
- Standard status codes: `200` OK, `201` Created, `204` No Content, `400` validation,
  `401` unauthenticated, `403` forbidden, `404` not found, `409` conflict, `429` too many requests.
- Rate limits (token bucket, per minute; `0` disables):

| Limit | Scope | Env var | Default |
|---|---|---|---|
| `POST /auth/register`, `POST /auth/login` | per client IP | `AUTH_RATE_PER_IP` | 20 |
| `POST /auth/login` | per email (any IP) | `LOGIN_RATE_PER_EMAIL` | 5 |

  Over the limit: `429` with a `Retry-After` header (seconds) and
  `{"error":{"code":"rate_limited",…}}`. The client IP honours `X-Forwarded-For`
  only from `TRUSTED_PROXIES` (default `127.0.0.1,::1`).
- Notes: `note` is always a string; an empty note is `""` (never `null` or a placeholder).

---

## Auth

### `POST /auth/register`
Register a new user.
Request:
```json
{ "name": "Nayeem Hasan", "email": "n.hasan@ledger.bd", "password": "•••••" }
```
Response `201`:
```json
{ "token": "<jwt>", "user": { "id": "u1", "name": "Nayeem Hasan", "email": "n.hasan@pocket.app" } }
```
`email` is trimmed and lower-cased before it is stored, so `" N.Hasan@Pocket.app "`
and `n.hasan@pocket.app` are the same account.
`400` if any field is missing, the email is invalid, or the password is under 6
characters; `409` if the email is already registered.

A new account starts with default categories (expense: Food, Transport,
Groceries, Bills, Health, Shopping, Other; income: Salary, Freelance, Other;
debt: Friends, Family) and default settings, created in the same transaction.

### `POST /auth/login`
Request:
```json
{ "email": "n.hasan@pocket.app", "password": "•••••" }
```
Response `200`:
```json
{ "token": "<jwt>", "user": { "id": "u1", "name": "Nayeem Hasan", "email": "n.hasan@pocket.app" } }
```
Email matching is case-insensitive. `400` if either field missing; `401` if
credentials are invalid (same response and timing for an unknown email and a
wrong password); `429` when rate limited.

### Tokens
The token is an HS256 JWT carrying only `sub` (user id), `jti` (token id), `ver`
(session generation), `iat` and `exp`. It lives `ACCESS_TOKEN_EXPIRE_MINUTES`
(default 1440, one day). Name and email are not in it: every request loads the
user, so a renamed account shows the new name at once and a deleted account gets
`401`.

`ver` must match the user's `token_version`. Logout and a password change bump it,
which ends **every** token issued before, on every device, and that survives server
restarts. A user row is cached in memory for `CACHE_TTL_SECONDS`; a bump made by the
same server takes effect immediately.

`401 unauthorized` for a missing, malformed, expired or wrongly signed token, a
token without `exp` or `sub`, an outdated `ver`, or a deleted account. Clients
should then send the user to sign in.

### `POST /auth/logout`
`204`. Signs the user out everywhere: every token issued so far stops working.

### `GET /auth/me`
Returns the current user profile and a fresh token (sliding session). Clients
should store the new token, so an app opened at least once a day stays signed in.
Not cached.
```json
{ "id": "u1", "name": "Nayeem Hasan", "email": "n.hasan@pocket.app", "token": "<jwt>" }
```

### `PATCH /auth/me`
Update profile fields. Body (all fields optional):
```json
{ "name": "Nayeem H.", "email": "new@ledger.bd", "password": "•••••" }
```
Only the fields sent are changed. `name` is trimmed and must not be blank,
`email` is trimmed and lower-cased (`409` if another account uses it), and
`password` must be at least 6 characters (`400` otherwise).

Response `200` — same shape as login, with a **fresh token**. Clients should
replace their stored token with it. Changing the password ends every other
session (all earlier tokens get `401`); the returned token is the only one that
still works. A name or email change signs nobody out.
```json
{ "token": "<jwt>", "user": { "id": "…", "name": "Nayeem H.", "email": "new@ledger.bd" } }
```

### `GET /healthz`
No auth. Pings the database (2 s timeout): `200 {"status":"ok"}`, or
`503 {"status":"unavailable"}` when it can't be reached. Used by the deploy
health check and uptime monitors. `Cache-Control: no-store`.

---

## Dashboard

Read-only aggregates computed server-side (cached like every other `GET` — see
Conventions).

### `GET /dashboard?month=2026-08` · `GET /dashboard?date=2026-08-29`
Full dashboard payload for a window. Pass `date=YYYY-MM-DD` for a single day, or
`month=YYYY-MM` for a whole month (default: current month). `date` wins if both
are given. All figures (`monthIncome`, `monthExpense`, `expenseByCategory`, …)
are scoped to the selected window; `label`/`isDay` describe it. `budgets` always
track the month containing the window.

`balance` ("in your pocket", all-time) = total income − total expense − money
lent out and not yet repaid + money borrowed and not yet repaid. `debts.lent`
and `debts.borrowed` are likewise **outstanding** amounts (net of payments), so
`balance` and the debts snapshot reconcile.
```json
{
  "month": "2026-08",
  "date": "",
  "label": "August 2026",
  "isDay": false,
  "balance": 214830,
  "monthIncome": 124900,
  "monthExpense": 30480,
  "monthNet": 94420,
  "expenseCount": 11,
  "incomeCount": 4,
  "savingsRatePct": 76,
  "expenseByCategory": [
    { "category": "Groceries", "amount": 13200, "pct": 43 }
  ],
  "incomeByCategory": [
    { "category": "Salary", "amount": 82000, "pct": 66 }
  ],
  "budgets": [
    { "category": "Groceries", "spent": 13200, "limit": 12000, "overLimit": true }
  ],
  "debts": {
    "lent": 20500,
    "borrowed": 31000,
    "net": -10500,
    "openCount": 4,
    "settledCount": 1
  }
}
```

### `GET /dashboard/summary?month=2026-08` · `?date=2026-08-29`
Lightweight summary for header widgets. Same `month` / `date` window rules as
`/dashboard`.
```json
{
  "month": "2026-08",
  "balance": 214830,
  "monthIncome": 124900,
  "monthExpense": 30480,
  "monthNet": 94420
}
```

### `GET /dashboard/trend`
Income/expense totals for the current month and the five before it, oldest first.
```json
{
  "points": [
    { "month": "2026-03", "income": 112000, "expense": 71000 },
    { "month": "2026-08", "income": 124900, "expense": 30480 }
  ]
}
```

---

## Income

`Income`
```json
{
  "id": "n1",
  "date": "2026-08-01",
  "category": "Salary",
  "amount": 82000,
  "note": "August payroll"
}
```
`amount` — integer > 0 (required). `note` — optional, up to 200 characters, defaults to `""`.

| Method | Path | Description |
|---|---|---|
| GET | `/income?month=2026-08` | List income entries; `date=YYYY-MM-DD` for one day; omit both for all |
| POST | `/income` | Create — body `{ date, category, amount, note? }` |
| GET | `/income/{id}` | Fetch one |
| PATCH | `/income/{id}` | Update any mutable field |
| DELETE | `/income/{id}` | Delete |

### Income categories

`IncomeCategory`
```json
{ "id": "i1", "name": "Salary" }
```

| Method | Path | Description |
|---|---|---|
| GET | `/income/categories` | List all |
| POST | `/income/categories` | Create — body `{ "name": "Freelance" }` |
| PATCH | `/income/categories/{id}` | Rename — body `{ "name": "Consulting" }` |
| DELETE | `/income/categories/{id}` | Delete |

---

## Expenses

`Expense`
```json
{
  "id": "e1",
  "date": "2026-08-02",
  "category": "Groceries",
  "amount": 4820,
  "note": "Monthly staples, Agora",
  "method": "bKash"
}
```
`method` — one of `Cash`, `bKash`, `Card`, `Bank transfer`.
`amount` — integer > 0 (required). `note` — optional, up to 200 characters, defaults to `""`.

| Method | Path | Description |
|---|---|---|
| GET | `/expenses?month=2026-08` | List expenses; `date=YYYY-MM-DD` for one day; omit both for all |
| POST | `/expenses` | Create — body `{ date, category, amount, note?, method? }` |
| GET | `/expenses/{id}` | Fetch one |
| PATCH | `/expenses/{id}` | Update any mutable field |
| DELETE | `/expenses/{id}` | Delete |

`400 validation_error` if `amount <= 0`.

### Expense categories

`ExpenseCategory`
```json
{ "id": "c1", "name": "Groceries", "limit": 12000 }
```
`limit` — integer, `0` means no ceiling.

| Method | Path | Description |
|---|---|---|
| GET | `/expense-categories` | List all |
| POST | `/expense-categories` | Create — body `{ "name": "Schooling", "limit": 5000 }` |
| PATCH | `/expense-categories/{id}` | Update — body `{ name?, limit? }` |
| DELETE | `/expense-categories/{id}` | Delete |

---

## Budgets

A budget sets a spending ceiling for an expense category within a given month.
`spent` and `remaining` are computed server-side from expenses in that month.

`Budget`
```json
{
  "id": "b1",
  "category": "Groceries",
  "month": "2026-08",
  "limit": 12000,
  "spent": 8400,
  "remaining": 3600,
  "overLimit": false
}
```

| Method | Path | Description |
|---|---|---|
| GET | `/budgets?month=2026-08` | List one month's budgets (by category). Without `month`: every budget, newest month first, paginated (`limit`, `cursor`) |
| POST | `/budgets` | Create — body `{ "category": "Groceries", "month": "2026-08", "limit": 12000 }` |
| GET | `/budgets/{id}` | Fetch one |
| PATCH | `/budgets/{id}` | Update `category`, `month`, or `limit` |
| DELETE | `/budgets/{id}` | Delete |

One budget per category per month: create or update to a `(category, month)`
that already has a budget returns `409`. `limit` must be ≥ 0 and `month` a valid
`YYYY-MM`; `GET /budgets/summary` requires `month`.
| POST | `/budgets/import` | Copy previous month's budgets into `month` — body `{ "month": "2026-08" }`. Skips categories already budgeted. Returns `{ fromMonth, month, imported, skipped }` |

### `GET /budgets/summary?month=2026-08`
Aggregate across all budgets for the month.
```json
{
  "month": "2026-08",
  "totalLimit": 50000,
  "totalSpent": 31200,
  "totalRemaining": 18800,
  "overLimitCount": 1,
  "budgetCount": 5
}
```

### `GET /budgets/{id}/usage`
Spending breakdown within a specific budget.
```json
{
  "budget": { "id": "b1", "category": "Groceries", "month": "2026-08", "limit": 12000 },
  "spent": 8400,
  "remaining": 3600,
  "overLimit": false,
  "expenses": [
    { "id": "e1", "date": "2026-08-02", "amount": 4820, "note": "Agora run" }
  ]
}
```

---

## Accounts / Wallets

An account represents a real-world money source (cash, bank, MFS, card).
Change `balance` with `POST /accounts/{id}/adjust`, which adds to the stored
value, so concurrent adjustments all count. `PATCH` can still set it outright
and only writes the fields you send.

`Account`
```json
{
  "id": "a1",
  "name": "bKash",
  "type": "mobile_banking",
  "balance": 14500,
  "note": "Personal MFS"
}
```
`type` — one of `cash`, `bank`, `mobile_banking`, `card`.

| Method | Path | Description |
|---|---|---|
| GET | `/accounts` | List all accounts |
| POST | `/accounts` | Create — body `{ "name": "bKash", "type": "mobile_banking", "balance": 0, "note?" }` |
| GET | `/accounts/{id}` | Fetch one |
| PATCH | `/accounts/{id}` | Update `name`, `type`, `balance`, or `note` |
| DELETE | `/accounts/{id}` | Delete |

### `POST /accounts/{id}/adjust`
Body `{ "delta": 500 }` (negative to spend; `0` is `400`). Runs
`balance = balance + delta` in the database and returns the updated `Account`.
`400` if the balance would go below zero, `404` for another user's account.

### `GET /accounts/{id}/balance`
```json
{ "id": "a1", "name": "bKash", "balance": 14500 }
```

---

## Debts (Lending / Borrowing)

Tracks money you lent out or borrowed. Supports **partial payments** — each
repayment is recorded individually, and `paidAmount` / `remaining` are updated
automatically. `settled` becomes `true` once `remaining == 0`, but can also be
forced via `PATCH /debts/{id}`.

`Debt`
```json
{
  "id": "d1",
  "kind": "lent",
  "person": "Rashed Karim",
  "amount": 500,
  "paidAmount": 200,
  "remaining": 300,
  "date": "2026-07-19",
  "due": "2026-09-01",
  "note": "Bridge until his salary",
  "settled": false
}
```
`kind` — `lent` or `borrowed`. `due` — optional due date. `date` set server-side on create.
`paidAmount` and `remaining` are read-only computed fields.

| Method | Path | Description |
|---|---|---|
| GET | `/debts?kind=lent` | List debts newest first; optional `kind` filter; paginated (`limit`, `cursor`) |
| POST | `/debts` | Create — body `{ "kind": "lent", "person": "...", "amount": 500, "due?", "note?" }` |
| GET | `/debts/{id}` | Fetch one |
| PATCH | `/debts/{id}` | Update `person`, `amount`, `due` (`""` clears it), `note`, or force `settled: true`. `400` if `amount` would drop below what has been paid |
| DELETE | `/debts/{id}` | Delete |

`400 validation_error`: `person` required, `amount > 0` required.

### Debt payments (partial repayment)

`Payment`
```json
{ "id": "pay1", "amount": 200, "date": "2026-08-10", "note": "First installment" }
```

**Example flow:** Lend 500 → record payment of 200 → `paidAmount: 200, remaining: 300, settled: false`.
Record another payment of 300 → `paidAmount: 500, remaining: 0, settled: true`.

| Method | Path | Description |
|---|---|---|
| POST | `/debts/{id}/payments` | Record a payment — body `{ "amount": 200, "note?" }`; `date` set server-side. `400` if it exceeds the remaining amount; the debt is settled when fully paid. Payments on one debt are serialised (row lock), so concurrent payments can't overpay |
| GET | `/debts/{id}/payments` | List all payments for this debt |
| DELETE | `/debts/{id}/payments/{paymentId}` | Remove a payment; recalculates `paidAmount` / `remaining` |

`400 validation_error` if `amount <= 0` or `amount > remaining`.

### Debt aggregates

### `GET /debts/summary`
```json
{
  "totalLent": 20500,
  "totalBorrowed": 31000,
  "totalLentPaid": 8000,
  "totalBorrowedPaid": 12000,
  "netOwed": -10500,
  "openCount": 4,
  "settledCount": 1
}
```

### `GET /debts/upcoming`
Open debts due from today through 7 days from today (inclusive), sorted by
`due` ascending. A debt due today is upcoming, not overdue.
Returns an array of `Debt` objects.

### `GET /debts/overdue`
Open debts whose `due` date is before today (a debt due today is not overdue), sorted by `due` ascending (oldest first).
Returns an array of `Debt` objects.

---

## Projects (Shared Pots / Savings Goals)

A project pools contributions from multiple named members toward a target amount.
Members are free-text names, not linked user accounts.

`Project`
```json
{
  "id": "p1",
  "name": "Sylhet retreat, August",
  "target": 90000,
  "note": "Four households, three nights, transport shared.",
  "members": ["Nayeem Hasan", "Farhana Rahim", "Rashed Karim", "Tanvir Alam"]
}
```
`target` — integer, `0` means open (no target).

A `GET /projects` item has `members` and contribution totals, not the
contributions themselves (load those from `GET /projects/{id}`):
```json
{ "id": "p1", "name": "Sylhet retreat, August", "target": 90000, "note": "…",
  "members": ["Nayeem Hasan"], "totalCredit": 52000, "totalDebit": 4000,
  "total": 48000, "contributionCount": 17 }
```

| Method | Path | Description |
|---|---|---|
| GET | `/projects` | List projects alphabetically, paginated (`limit`, `cursor`). Items carry totals instead of contributions (see below) |
| POST | `/projects` | Create — body `{ "name": "...", "target": 90000, "note?" }`; creator auto-added as first member |
| GET | `/projects/{id}` | Fetch one with `members` and `contributions` embedded |
| PATCH | `/projects/{id}` | Update `name`, `target`, or `note` |
| DELETE | `/projects/{id}` | Delete |

### Project members

| Method | Path | Description |
|---|---|---|
| GET | `/projects/{id}/members` | List members |
| POST | `/projects/{id}/members` | Add member — body `{ "name": "Shirin Ara" }`; `201` when added, `200` with the existing member if already present |
| GET | `/projects/{id}/members/{memberId}` | Member detail with their contributions |
| DELETE | `/projects/{id}/members/{memberId}` | Remove member (only if they have no contributions) |

`GET /projects/{id}/members/{memberId}` response:
```json
{
  "name": "Nayeem Hasan",
  "totalContributed": 22000,
  "contributions": [
    { "id": "k1", "amount": 22000, "txn": "TRX-8842019", "date": "2026-07-28" }
  ]
}
```

### Project contributions

`Contribution`
```json
{ "id": "k1", "member": "Nayeem Hasan", "kind": "debit", "amount": 22000, "txn": "TRX-8842019", "date": "2026-07-28" }
```
`kind` is `credit` (money into the pot) or `debit` (money out); it defaults to `debit`.

| Method | Path | Description |
|---|---|---|
| GET | `/projects/{id}/contributions` | List all contributions |
| POST | `/projects/{id}/contributions` | Add — body `{ "member": "...", "amount": 22000, "txn": "TRX-8842019" }`; `date` set server-side |
| GET | `/projects/{id}/contributions/{contributionId}` | Fetch one |
| PATCH | `/projects/{id}/contributions/{contributionId}` | Update `member`, `amount`, or `txn` |
| DELETE | `/projects/{id}/contributions/{contributionId}` | Remove |

`400 validation_error`: `amount > 0` and non-empty `txn` required, and `member`
must be an existing member of the project (on create and update).

### `GET /projects/{id}/summary`
```json
{
  "target": 90000,
  "totalContributed": 64000,
  "remaining": 26000,
  "pct": 71,
  "memberCount": 4
}
```

---

## Settings

`Settings`
```json
{ "currencySymbol": "৳", "density": "Comfortable", "showTrend": true, "autoOpenAddExpense": true }
```
`currencySymbol` — 1 to 4 characters. `density` — `Comfortable` or `Compact`.
`showTrend` — show the 6-month chart on the dashboard. `autoOpenAddExpense` —
open "Log an expense" when the app is opened or reloaded on the dashboard.

| Method | Path | Description |
|---|---|---|
| GET | `/settings` | Fetch current user's display preferences |
| PATCH | `/settings` | Update any subset of the fields above |

### Settings categories (global)

One endpoint set for expense, income and debt categories (`kind`). The
per-kind routes above (`/expense-categories`, `/income/categories`,
`/debt-categories`) follow the same rules.

| Method | Path | Description |
|---|---|---|
| POST | `/settings/categories` | Create — body `{ "name": "...", "kind": "expense" \| "income" \| "debt" }` |
| PATCH | `/settings/categories/{id}` | Rename — body `{ "name": "..." }` |
| DELETE | `/settings/categories/{id}[?moveTo={otherId}]` | Delete |

Rules:
- Names are trimmed, 1–40 characters, and unique per user and kind ignoring
  case: `409` on a duplicate (create or rename).
- Rename also renames every entry that uses the category (expenses and budgets,
  incomes, or debts), in one transaction.
- Delete of a category that entries still use returns `409`:
  `{"error":{"code":"category_in_use","message":"…","inUse":3}}`. Retry with
  `?moveTo=<id of another category of the same kind>` to move those entries
  first (budgets that would collide with the target's month are dropped).
  An unknown or other-kind `moveTo` is `400`.

---

## Entity Relationships

```
User 1──1 Settings
User 1──* ExpenseCategory
User 1──* IncomeCategory
User 1──* Expense        ──> ExpenseCategory (by name)
User 1──* Income         ──> IncomeCategory (by name)
User 1──* Budget         ──> ExpenseCategory (by name)
User 1──* Account
User 1──* Project
  Project 1──* Member (free-text name)
  Project 1──* Contribution ──> Member (by name)
User 1──* Debt
  Debt 1──* Payment
```

Categories are referenced from expenses/income/budgets by `name`, not by foreign key.
Renaming a category does not retroactively relabel past entries.
