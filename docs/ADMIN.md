# Running Pocket as an admin

Admins see who uses Pocket and can block accounts, help people back in,
and send messages. They never see anyone's money. The API is in
[API.md](API.md#admin).

## Making the first admin

Admins come only from the `ADMIN_EMAILS` setting (comma-separated). There is
no button to make someone an admin.

1. The person signs up normally.
2. Add their email to `ADMIN_EMAILS` in the server's environment, e.g.
   `ADMIN_EMAILS=nayeem@pocket.app,ops@pocket.app`.
3. Restart the server. At start-up every listed account that exists becomes
   an admin, and an audit row records it (`grant_admin`, by "System").
4. They sign out and in again (or reload); an **Admin** link appears in the
   sidebar and, on phones, in the **More** sheet.

An email listed before its account exists is promoted on the first restart
after sign-up.

## Removing an admin

Taking an email out of `ADMIN_EMAILS` does **not** demote it (so a typo can't
lock everyone out). Demote in the database:

```sql
UPDATE users SET role = 'user' WHERE lower(email) = lower('someone@example.com');
```

Then remove it from `ADMIN_EMAILS` too, or the next restart promotes it again.
The change applies within `CACHE_TTL_SECONDS` (default 30 s) on every server.

## What admins can and cannot see

| Admins can see | Admins can never see |
|---|---|
| Name, email, role | Amounts of any kind |
| When the account was made, when it was last used | Expenses, income, budgets, accounts, IOUs, projects |
| Active / inactive / blocked, the block reason | Categories, notes, payees |
| How many entries (expenses + income) it has — a count | Passwords (only bcrypt hashes are stored) |
| Whether a reset link is waiting to be used | Reset links after they were shown once |
| The admin audit log | Notifications the user got from the system |

A test (`TestAdminJSONNeverCarriesFinancialData`) checks every admin endpoint
for amount, note and category fields.

"Active" means not blocked and seen within `ACTIVE_DAYS` (default 30) days.

## Blocking an account

**Admin → Users →** the person's row **→ Block**. A reason is required (it goes
in the audit log, and the person never sees it).

- Every session ends at once: the app shows "This account has been blocked.
  Contact support." and signs out. Signing in gives the same message.
- Admins can't block themselves or another admin.
- **Undo** in the toast, or **Unblock** on the row, lets them sign in again.
  Old sessions stay ended.

## Handling "I forgot my password"

There is no self-service reset; an admin makes a one-time link.

1. Check it is really them (a known phone number, a reply from the account's
   email address). The link lets whoever has it take over the account.
2. **Admin → Users →** search their email **→ Reset password**.
3. Either:
   - **Copy link** and send it to them privately (chat or phone), or
   - **Email it** (only when the server has `SMTP_URL`): it goes to the email on
     the account, and you never see it.
4. The link works once, for 24 hours. Making a new one cancels the old one.
   Until it's used, the row shows **Must reset**.
5. They open it, choose a new password, and are signed out everywhere else.

If the account is blocked, the link won't work until you unblock it.

## Messages and announcements

- **Message** (on a user's row): one notification for that person. It shows in
  their bell with a "From Pocket" label and, if they turned it on, as a phone /
  desktop notification. Blocked users can't be messaged.
- **Announcements** (Admin → Announcements): the same, to everyone active
  right now. It is sent in the background in batches; the page shows progress.
  One at a time.
- Limits per admin: `ADMIN_NOTIFY_PER_MIN` (30) a minute and
  `ADMIN_NOTIFY_PER_DAY` (300) direct messages a day.
- Links can only point inside the app (a fixed list of pages).

## Web Push and email (optional)

| Setting | Turns on |
|---|---|
| `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY`, `VAPID_SUBJECT` | Notifications on users' devices (they opt in per device in Settings). Make keys with `make -C backend vapid`. Keep the private key secret; changing keys makes every device subscribe again. |
| `SMTP_URL` (+ `PUBLIC_URL`) | "Email it" for reset links. |

Without them, everything still works in-app.

## Audit log

**Admin → Audit log** lists every admin action, newest first, filterable by
admin and action: blocks (with reason), unblocks, reset links (copied or
emailed, never the link itself), messages (title), announcements, and admins
made by `ADMIN_EMAILS`. Rows are written in the same transaction as the action,
so there is no action without a record.

## Monitoring

Once an hour (and at shutdown) the server logs a `notify: metrics` line with
counters since start-up: `created` (notifications stored), `push_sent`,
`push_failed`, `push_removed` (devices that unsubscribed) and `push_dropped`
(pushes skipped because the queue was full; the notifications are still in the
bell). A growing `push_dropped` means the push services are slow or the
announcement batches are too fast.
