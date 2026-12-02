package server_test

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/MRashedHossain/pocket/internal/config"
	"github.com/MRashedHossain/pocket/internal/testutil"
)

type adminUser struct {
	ID            string
	Name          string
	Email         string
	Role          string
	Status        string
	LastSeenAt    *time.Time
	Blocked       bool
	BlockedReason string
	EntryCount    int
	ResetPending  bool
}

func adminList(t *testing.T, env *testutil.Env, token, query string) []adminUser {
	t.Helper()
	var out []adminUser
	mustDo(t, env, http.MethodGet, "/api/v1/admin/users"+query, token, nil, http.StatusOK).JSON(t, &out)
	return out
}

func names(us []adminUser) string {
	n := make([]string, len(us))
	for i, u := range us {
		n[i] = u.Name
	}
	sort.Strings(n)
	return strings.Join(n, ",")
}

// seen sets a user's last_seen_at (nil: never).
func seen(t *testing.T, env *testutil.Env, id string, at *time.Time) {
	t.Helper()
	if err := env.DB.Exec(`UPDATE users SET last_seen_at = ? WHERE id = ?`, at, id).Error; err != nil {
		t.Fatal(err)
	}
}

func ago(d time.Duration) *time.Time { t := time.Now().Add(-d); return &t }

func TestAdminUserListFiltersByStatus(t *testing.T) {
	env := testutil.New(t)
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	alice := env.Register(t, "Alice")
	bob := env.Register(t, "Bob")
	carol := env.Register(t, "Carol")
	dave := env.Register(t, "Dave")
	for _, amt := range []int{100, 200} {
		mustDo(t, env, http.MethodPost, "/api/v1/expenses", alice.Token,
			map[string]any{"amount": amt, "category": "Food", "date": "2026-12-01"}, http.StatusCreated)
	}
	seen(t, env, alice.ID, ago(time.Hour))
	seen(t, env, bob.ID, ago(40*24*time.Hour))
	seen(t, env, carol.ID, nil)
	seen(t, env, dave.ID, ago(time.Hour))
	block(t, env, dave.ID)

	for q, want := range map[string]string{
		"":                 "Alice,Root", // default: active
		"?status=active":   "Alice,Root",
		"?status=inactive": "Bob,Carol",
		"?status=blocked":  "Dave",
		"?status=all":      "Alice,Bob,Carol,Dave,Root",
	} {
		if got := names(adminList(t, env, root.Token, q)); got != want {
			t.Errorf("%q: %s, want %s", q, got, want)
		}
	}
	mustDo(t, env, http.MethodGet, "/api/v1/admin/users?status=gone", root.Token, nil, http.StatusBadRequest)

	res := mustDo(t, env, http.MethodGet, "/api/v1/admin/users?status=all", root.Token, nil, http.StatusOK)
	var all []adminUser
	res.JSON(t, &all)
	for _, u := range all {
		switch u.Name {
		case "Alice":
			if u.EntryCount != 2 || u.Blocked || u.Status != "active" {
				t.Errorf("Alice = %+v, want 2 entries", u)
			}
		case "Dave":
			if !u.Blocked || u.BlockedReason != "spam" || u.Status != "blocked" {
				t.Errorf("Dave = %+v, want blocked for spam", u)
			}
		case "Bob", "Carol":
			if u.Status != "inactive" {
				t.Errorf("%s status = %q, want inactive", u.Name, u.Status)
			}
		case "Root":
			if u.Role != "admin" {
				t.Errorf("Root role = %q", u.Role)
			}
		}
	}
	// Sorted by last seen, newest first; never-seen users last.
	if all[len(all)-1].Name != "Carol" {
		t.Errorf("never-seen user is not last: %s", all[len(all)-1].Name)
	}
	// D6: no financial data.
	for _, bad := range []string{"amount", "category", "note", "Food"} {
		if strings.Contains(res.Body.String(), bad) {
			t.Errorf("admin list leaks %q: %s", bad, res.Body)
		}
	}

	if got := env.Do(t, http.MethodGet, "/api/v1/admin/users", alice.Token, nil).Code; got != http.StatusNotFound {
		t.Fatalf("non-admin: %d, want 404", got)
	}
}

func TestAdminUserSearch(t *testing.T) {
	env := testutil.New(t)
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	env.Register(t, "Percy")
	env.Register(t, "Pam")
	sale := env.Register(t, "Sale")
	env.DB.Exec(`UPDATE users SET name = '50% Sale' WHERE id = ?`, sale.ID)
	under := env.Register(t, "Under")
	env.DB.Exec(`UPDATE users SET name = 'a_b' WHERE id = ?`, under.ID)

	for q, want := range map[string]string{
		"pe":          "Percy",    // name, case-insensitive
		"PAM-":        "Pam",      // email
		"0%":          "50% Sale", // % is literal
		"a_":          "a_b",      // _ is literal ("Pam" would match a_ as a wildcard)
		"%":           "",         // too short, checked below
		"zz-not":      "",         // no match
		"example.com": "50% Sale,Pam,Percy,Root,a_b",
	} {
		if q == "%" {
			continue
		}
		got := names(adminList(t, env, root.Token, "?status=all&q="+url.QueryEscape(q)))
		if got != want {
			t.Errorf("q=%q: %q, want %q", q, got, want)
		}
	}
	mustDo(t, env, http.MethodGet, "/api/v1/admin/users?status=all&q=a", root.Token, nil, http.StatusBadRequest)
}

func TestAdminUserListPagesEveryUserOnce(t *testing.T) {
	env := testutil.New(t)
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	// 30 users: some share a last-seen time, some were never seen.
	same := time.Now().Add(-time.Hour).Truncate(time.Second)
	for i := range 30 {
		var at any
		switch i % 3 {
		case 0:
			at = same
		case 1:
			at = time.Now().Add(-time.Duration(i) * time.Minute)
		}
		if err := env.DB.Exec(`INSERT INTO users (id, name, email, hashed_password, created_at, last_seen_at)
			VALUES (?, ?, ?, 'x', now(), ?)`, fmt.Sprintf("u-%02d", i), fmt.Sprintf("User %02d", i),
			fmt.Sprintf("u%02d@example.com", i), at).Error; err != nil {
			t.Fatal(err)
		}
	}
	ids, sizes := pages(t, env, root.Token, "/api/v1/admin/users?status=all", 7)
	if len(ids) != 31 {
		t.Fatalf("paged %d users in pages %v, want 31", len(ids), sizes)
	}
	seenID := map[string]bool{}
	for _, id := range ids {
		if seenID[id] {
			t.Fatalf("user %s appears twice", id)
		}
		seenID[id] = true
	}
	var full []adminUser
	mustDo(t, env, http.MethodGet, "/api/v1/admin/users?status=all&limit=200", root.Token, nil, http.StatusOK).JSON(t, &full)
	for i := range full {
		if full[i].ID != ids[i] {
			t.Fatalf("paged order differs from the full list at %d", i)
		}
	}
	mustDo(t, env, http.MethodGet, "/api/v1/admin/users?cursor=bad", root.Token, nil, http.StatusBadRequest)
}

func TestAdminUserListQueryCountIsFlat(t *testing.T) {
	env := testutil.New(t)
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	addUsers := func(from, to int) {
		for i := from; i < to; i++ {
			env.DB.Exec(`INSERT INTO users (id, name, email, hashed_password, created_at, last_seen_at)
				VALUES (?, ?, ?, 'x', now(), now())`, fmt.Sprintf("q-%03d", i), "Q", fmt.Sprintf("q%03d@example.com", i))
		}
	}
	addUsers(0, 3)
	adminList(t, env, root.Token, "") // records root's last_seen_at, so it isn't counted below
	few := queriesFor(t, env, root.Token, "/api/v1/admin/users?status=all")
	addUsers(3, 60)
	many := queriesFor(t, env, root.Token, "/api/v1/admin/users?status=all")
	if few != many {
		t.Fatalf("queries grew with users: %d for 4, %d for 61", few, many)
	}
}

func TestAdminUserDetailShowsAudit(t *testing.T) {
	env := testutil.New(t)
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	alice := env.Register(t, "Alice")
	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/"+alice.ID+"/block", root.Token, map[string]string{"reason": "spam"}, http.StatusOK)
	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/"+alice.ID+"/unblock", root.Token, nil, http.StatusOK)

	var d struct {
		adminUser
		Audit []struct {
			Action    string
			AdminName *string
			Detail    map[string]string
		}
	}
	mustDo(t, env, http.MethodGet, "/api/v1/admin/users/"+alice.ID, root.Token, nil, http.StatusOK).JSON(t, &d)
	if d.Email != alice.Email || len(d.Audit) != 2 || d.Audit[0].Action != "unblock" || d.Audit[1].Action != "block" ||
		d.Audit[1].Detail["reason"] != "spam" || d.Audit[1].AdminName == nil || *d.Audit[1].AdminName != "Root" {
		t.Fatalf("detail = %+v", d)
	}
	mustDo(t, env, http.MethodGet, "/api/v1/admin/users/nope", root.Token, nil, http.StatusNotFound)
}

// ── Phase 4: block / unblock ─────────────────────────────────────────────────

func auditCount(t *testing.T, env *testutil.Env, target, action string) int {
	t.Helper()
	var n int
	env.DB.Raw(`SELECT COUNT(*) FROM admin_audit WHERE target_user_id = ? AND action = ?`, target, action).Scan(&n)
	return n
}

func TestBlockAndUnblock(t *testing.T) {
	// User cache on: the block must still apply at once on this server.
	env := testutil.New(t, func(c *config.Config) { c.CacheTTL = time.Minute })
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	other := env.Register(t, "Boss")
	makeAdmin(t, env, other)
	alice := env.Register(t, "Alice")
	var second struct{ Token string }
	env.Login(t, alice.Email, alice.Password).JSON(t, &second)
	for _, tok := range []string{alice.Token, second.Token} {
		mustDo(t, env, http.MethodGet, meURL, tok, nil, http.StatusOK) // cached as not blocked
	}

	blockURL := "/api/v1/admin/users/" + alice.ID + "/block"
	mustDo(t, env, http.MethodPost, blockURL, root.Token, map[string]string{"reason": "  "}, http.StatusBadRequest)
	mustDo(t, env, http.MethodPost, blockURL, root.Token, map[string]string{"reason": strings.Repeat("x", 201)}, http.StatusBadRequest)
	var out adminUser
	mustDo(t, env, http.MethodPost, blockURL, root.Token, map[string]string{"reason": "Fraud"}, http.StatusOK).JSON(t, &out)
	if !out.Blocked || out.BlockedReason != "Fraud" {
		t.Fatalf("block response = %+v", out)
	}
	for _, tok := range []string{alice.Token, second.Token} {
		if res := env.Do(t, http.MethodGet, "/api/v1/expenses", tok, nil); res.Code != http.StatusForbidden ||
			!strings.Contains(res.Body.String(), "account_blocked") {
			t.Fatalf("blocked token: %d %s, want 403", res.Code, res.Body)
		}
	}
	if got := env.Login(t, alice.Email, alice.Password).Code; got != http.StatusForbidden {
		t.Fatalf("login while blocked: %d, want 403", got)
	}
	// Again: no change, no second audit row.
	mustDo(t, env, http.MethodPost, blockURL, root.Token, map[string]string{"reason": "Other"}, http.StatusOK).JSON(t, &out)
	if out.BlockedReason != "Fraud" || auditCount(t, env, alice.ID, "block") != 1 {
		t.Fatalf("second block changed things: %+v, audits %d", out, auditCount(t, env, alice.ID, "block"))
	}

	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/"+root.ID+"/block", root.Token, map[string]string{"reason": "x"}, http.StatusConflict)
	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/"+other.ID+"/block", root.Token, map[string]string{"reason": "x"}, http.StatusConflict)
	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/nope/block", root.Token, map[string]string{"reason": "x"}, http.StatusNotFound)
	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/nope/unblock", root.Token, nil, http.StatusNotFound)

	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/"+alice.ID+"/unblock", root.Token, nil, http.StatusOK).JSON(t, &out)
	if out.Blocked || out.BlockedReason != "" {
		t.Fatalf("unblock response = %+v", out)
	}
	// Old sessions stay ended; signing in again works.
	if got := env.Do(t, http.MethodGet, meURL, alice.Token, nil).Code; got != http.StatusUnauthorized {
		t.Fatalf("old token after unblock: %d, want 401", got)
	}
	if got := env.Login(t, alice.Email, alice.Password).Code; got != http.StatusOK {
		t.Fatalf("login after unblock: %d", got)
	}
	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/"+alice.ID+"/unblock", root.Token, nil, http.StatusOK)
	if b, u := auditCount(t, env, alice.ID, "block"), auditCount(t, env, alice.ID, "unblock"); b != 1 || u != 1 {
		t.Fatalf("audit rows: %d block, %d unblock, want 1 each", b, u)
	}
}

// ── Phase 4: reset links ─────────────────────────────────────────────────────

func resetLink(t *testing.T, env *testutil.Env, adminToken, userID string) string {
	t.Helper()
	var out struct {
		ResetURL  string
		ExpiresAt time.Time
	}
	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/"+userID+"/reset-password", adminToken, nil, http.StatusCreated).JSON(t, &out)
	if !strings.HasPrefix(out.ResetURL, "/reset-password/") || time.Until(out.ExpiresAt) < 23*time.Hour {
		t.Fatalf("reset link = %+v", out)
	}
	return strings.TrimPrefix(out.ResetURL, "/reset-password/")
}

func useReset(t *testing.T, env *testutil.Env, token, password string) testutil.Response {
	t.Helper()
	return env.Do(t, http.MethodPost, "/api/v1/auth/reset-password", "", map[string]string{"token": token, "password": password})
}

func wantInvalidToken(t *testing.T, res testutil.Response, what string) {
	t.Helper()
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"invalid_token"`) {
		t.Fatalf("%s: %d %s, want 400 invalid_token", what, res.Code, res.Body)
	}
}

func TestResetLinkWorksOnce(t *testing.T) {
	env := testutil.New(t)
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	alice := env.Register(t, "Alice")
	token := resetLink(t, env, root.Token, alice.ID)

	var check struct {
		Valid bool
		Email string
	}
	mustDo(t, env, http.MethodGet, "/api/v1/auth/reset-password/"+token, "", nil, http.StatusOK).JSON(t, &check)
	if !check.Valid || check.Email != "a•••"+alice.Email[strings.Index(alice.Email, "@"):] {
		t.Fatalf("check = %+v", check)
	}
	var list []adminUser
	mustDo(t, env, http.MethodGet, "/api/v1/admin/users?status=all&q=alice", root.Token, nil, http.StatusOK).JSON(t, &list)
	if len(list) != 1 || !list[0].ResetPending {
		t.Fatalf("list should flag the pending reset: %+v", list)
	}

	if res := useReset(t, env, token, "short"); res.Code != http.StatusBadRequest {
		t.Fatalf("short password: %d", res.Code)
	}
	if res := useReset(t, env, token, "brand-new-pass"); res.Code != http.StatusNoContent {
		t.Fatalf("reset: %d %s", res.Code, res.Body)
	}
	wantInvalidToken(t, useReset(t, env, token, "another-pass"), "second use")
	mustDo(t, env, http.MethodGet, "/api/v1/auth/reset-password/"+token, "", nil, http.StatusOK).JSON(t, &check)
	if check.Valid {
		t.Fatal("a used link still checks as valid")
	}
	wantInvalidToken(t, useReset(t, env, "made-up-token", "another-pass"), "unknown token")

	if got := env.Login(t, alice.Email, alice.Password).Code; got != http.StatusUnauthorized {
		t.Fatalf("old password: %d, want 401", got)
	}
	if got := env.Login(t, alice.Email, "brand-new-pass").Code; got != http.StatusOK {
		t.Fatalf("new password: %d", got)
	}
	if got := env.Do(t, http.MethodGet, meURL, alice.Token, nil).Code; got != http.StatusUnauthorized {
		t.Fatalf("old session after reset: %d, want 401", got)
	}

	// The token is stored only as a hash, and never in the audit log.
	var n int
	env.DB.Raw(`SELECT COUNT(*) FROM password_resets WHERE token_hash = ? OR id = ?`, token, token).Scan(&n)
	var audit string
	env.DB.Raw(`SELECT string_agg(detail::text, ' ') FROM admin_audit WHERE target_user_id = ?`, alice.ID).Scan(&audit)
	if n != 0 || strings.Contains(audit, token) || !strings.Contains(audit, "expiresAt") {
		t.Fatalf("token stored in plain text (%d rows) or audit wrong: %s", n, audit)
	}
}

func TestResetLinkExpiresAndIsReplaced(t *testing.T) {
	env := testutil.New(t)
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	alice := env.Register(t, "Alice")

	first := resetLink(t, env, root.Token, alice.ID)
	second := resetLink(t, env, root.Token, alice.ID)
	wantInvalidToken(t, useReset(t, env, first, "brand-new-pass"), "replaced link")

	env.DB.Exec(`UPDATE password_resets SET expires_at = now() - interval '1 minute' WHERE user_id = ?`, alice.ID)
	wantInvalidToken(t, useReset(t, env, second, "brand-new-pass"), "expired link")

	third := resetLink(t, env, root.Token, alice.ID)
	block(t, env, alice.ID)
	wantInvalidToken(t, useReset(t, env, third, "brand-new-pass"), "link for a blocked user")
	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/nope/reset-password", root.Token, nil, http.StatusNotFound)
	if got := env.Do(t, http.MethodPost, "/api/v1/admin/users/"+alice.ID+"/reset-password", alice.Token, nil).Code; got == http.StatusCreated {
		t.Fatal("a non-admin made a reset link")
	}
}

func TestResetEndpointsAreRateLimited(t *testing.T) {
	env := testutil.New(t, func(c *config.Config) { c.AuthRatePerIP = 3 })
	for i := 0; i < 3; i++ {
		env.Do(t, http.MethodGet, "/api/v1/auth/reset-password/x", "", nil)
	}
	if res := useReset(t, env, "x", "brand-new-pass"); res.Code != http.StatusTooManyRequests {
		t.Fatalf("4th call: %d, want 429", res.Code)
	}
}
