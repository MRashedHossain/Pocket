package server_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MRashedHossain/pocket/internal/config"
	"github.com/MRashedHossain/pocket/internal/db"
	"github.com/MRashedHossain/pocket/internal/middleware"
	"github.com/MRashedHossain/pocket/internal/testutil"
)

func makeAdmin(t *testing.T, env *testutil.Env, u testutil.User) {
	t.Helper()
	if err := db.EnsureAdmins(env.DB, []string{u.Email}); err != nil {
		t.Fatal(err)
	}
	middleware.ForgetUser(u.ID)
}

func TestAdminRoutesAreHiddenFromUsers(t *testing.T) {
	env := testutil.New(t)
	user := env.Register(t, "Alice")
	admin := env.Register(t, "Root")
	makeAdmin(t, env, admin)

	if got := env.Do(t, http.MethodGet, "/api/v1/admin/stats", user.Token, nil); got.Code != http.StatusNotFound ||
		!strings.Contains(got.Body.String(), `"not_found"`) {
		t.Fatalf("user on admin API: %d %s, want 404 not_found", got.Code, got.Body)
	}
	if got := env.Do(t, http.MethodGet, "/api/v1/admin/stats", "", nil).Code; got != http.StatusUnauthorized {
		t.Fatalf("anonymous on admin API: %d, want 401", got)
	}
	var stats struct{ TotalUsers, ActiveUsers, BlockedUsers, NewThisWeek int }
	mustDo(t, env, http.MethodGet, "/api/v1/admin/stats", admin.Token, nil, http.StatusOK).JSON(t, &stats)
	if stats.TotalUsers != 2 || stats.NewThisWeek != 2 || stats.BlockedUsers != 0 || stats.ActiveUsers < 1 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestMeReportsRole(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	var me struct{ Role string }
	mustDo(t, env, http.MethodGet, meURL, u.Token, nil, http.StatusOK).JSON(t, &me)
	if me.Role != "user" {
		t.Fatalf("role %q, want user", me.Role)
	}
	makeAdmin(t, env, u)
	mustDo(t, env, http.MethodGet, meURL, u.Token, nil, http.StatusOK).JSON(t, &me)
	if me.Role != "admin" {
		t.Fatalf("role %q, want admin", me.Role)
	}
}

func TestEnsureAdminsPromotesOnceAndAudits(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Root")
	other := env.Register(t, "Alice")
	for i := 0; i < 2; i++ {
		// Case and spaces in the env var don't matter; unknown addresses are skipped.
		if err := db.EnsureAdmins(env.DB, []string{" " + strings.ToUpper(u.Email), "nobody@example.com"}); err != nil {
			t.Fatal(err)
		}
	}
	var roles []string
	env.DB.Raw(`SELECT role FROM users WHERE id IN (?, ?) ORDER BY name DESC`, u.ID, other.ID).Scan(&roles)
	if len(roles) != 2 || roles[0] != "admin" || roles[1] != "user" {
		t.Fatalf("roles (Root, Alice) = %v", roles)
	}
	var audits []struct {
		AdminID *string
		Action  string
		Detail  string
	}
	env.DB.Raw(`SELECT admin_id, action, detail::text AS detail FROM admin_audit WHERE target_user_id = ?`, u.ID).Scan(&audits)
	if len(audits) != 1 || audits[0].Action != "grant_admin" || audits[0].AdminID != nil ||
		!strings.Contains(audits[0].Detail, "ADMIN_EMAILS") {
		t.Fatalf("audit rows = %+v, want one system grant_admin", audits)
	}
	if err := env.DB.Exec(`UPDATE users SET role = 'owner' WHERE id = ?`, other.ID).Error; err == nil {
		t.Fatal("an unknown role was accepted")
	}
}

func block(t *testing.T, env *testutil.Env, userID string) {
	t.Helper()
	if err := env.DB.Exec(`UPDATE users SET blocked_at = now(), blocked_reason = 'spam' WHERE id = ?`, userID).Error; err != nil {
		t.Fatal(err)
	}
	middleware.ForgetUser(userID) // what the admin block endpoint will do
}

func TestBlockedUserIsLockedOut(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	block(t, env, u.ID)

	for _, path := range []string{meURL, "/api/v1/expenses", "/api/v1/settings"} {
		res := env.Do(t, http.MethodGet, path, u.Token, nil)
		if res.Code != http.StatusForbidden || !strings.Contains(res.Body.String(), `"account_blocked"`) {
			t.Fatalf("GET %s: %d %s, want 403 account_blocked", path, res.Code, res.Body)
		}
	}
	if res := env.Login(t, u.Email, u.Password); res.Code != http.StatusForbidden ||
		!strings.Contains(res.Body.String(), `"account_blocked"`) {
		t.Fatalf("login with the right password: %d %s, want 403", res.Code, res.Body)
	}
	if res := env.Login(t, u.Email, "wrong-password"); res.Code != http.StatusUnauthorized {
		t.Fatalf("login with a wrong password: %d, want 401 (blocked status must not leak)", res.Code)
	}

	env.DB.Exec(`UPDATE users SET blocked_at = NULL WHERE id = ?`, u.ID)
	middleware.ForgetUser(u.ID)
	if res := env.Login(t, u.Email, u.Password); res.Code != http.StatusOK {
		t.Fatalf("login after unblock: %d", res.Code)
	}
}

func TestBlockTakesEffectWithUserCacheOn(t *testing.T) {
	env := testutil.New(t, func(c *config.Config) { c.CacheTTL = time.Minute })
	u := env.Register(t, "Alice")
	mustDo(t, env, http.MethodGet, meURL, u.Token, nil, http.StatusOK) // warms the cache
	block(t, env, u.ID)
	if got := env.Do(t, http.MethodGet, meURL, u.Token, nil).Code; got != http.StatusForbidden {
		t.Fatalf("cached user after block: %d, want 403", got)
	}
}

func TestLastSeenIsWrittenAtMostEveryFewMinutes(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	lastSeen := func() (ts *time.Time) {
		env.DB.Raw(`SELECT last_seen_at FROM users WHERE id = ?`, u.ID).Scan(&ts)
		return ts
	}
	var unset bool
	env.DB.Raw(`SELECT last_seen_at IS NULL FROM users WHERE id = ?`, u.ID).Scan(&unset)
	if !unset {
		t.Fatal("last_seen_at set before any authenticated request")
	}
	mustDo(t, env, http.MethodGet, "/api/v1/expenses", u.Token, nil, http.StatusOK)
	first := lastSeen()
	if first == nil || time.Since(*first) > time.Minute {
		t.Fatalf("last_seen_at after a request = %v", first)
	}
	for i := 0; i < 50; i++ {
		mustDo(t, env, http.MethodGet, "/api/v1/expenses", u.Token, nil, http.StatusOK)
	}
	if got := lastSeen(); !got.Equal(*first) {
		t.Fatalf("last_seen_at rewritten within the interval: %v then %v", first, got)
	}

	env.DB.Exec(`UPDATE users SET last_seen_at = now() - interval '10 minutes' WHERE id = ?`, u.ID)
	mustDo(t, env, http.MethodGet, "/api/v1/expenses", u.Token, nil, http.StatusOK)
	if got := lastSeen(); time.Since(*got) > time.Minute {
		t.Fatalf("stale last_seen_at not refreshed: %v", got)
	}
}
