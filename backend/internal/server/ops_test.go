package server_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/MRashedHossain/pocket/internal/config"
	"github.com/MRashedHossain/pocket/internal/testutil"
)

func TestHealthzPingsTheDatabase(t *testing.T) {
	env := testutil.New(t)
	res := env.Do(t, http.MethodGet, "/api/v1/healthz", "", nil)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"ok"`) {
		t.Fatalf("healthz = %d %s", res.Code, res.Body)
	}
	sqlDB, _ := env.DB.DB()
	sqlDB.Close()
	if res := env.Do(t, http.MethodGet, "/api/v1/healthz", "", nil); res.Code != http.StatusServiceUnavailable {
		t.Fatalf("healthz with the database down = %d, want 503", res.Code)
	}
}

func withOrigin(origin string, preflight bool) func(*http.Request) {
	return func(r *http.Request) {
		r.Header.Set("Origin", origin)
		if preflight {
			r.Header.Set("Access-Control-Request-Method", "POST")
		}
	}
}

func TestCORSIsSameOriginByDefault(t *testing.T) {
	env := testutil.New(t)
	res := env.DoWith(t, http.MethodGet, "/api/v1/healthz", "", nil, withOrigin("https://evil.example", false))
	if got := res.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("Allow-Origin = %q, want none", got)
	}
	res = env.DoWith(t, http.MethodOptions, "/api/v1/expenses", "", nil, withOrigin("https://evil.example", true))
	if res.Header().Get("Access-Control-Allow-Origin") != "" || res.Code == http.StatusNoContent {
		t.Fatalf("preflight answered for an unknown origin: %d %v", res.Code, res.Header())
	}
}

func TestCORSAllowsOnlyConfiguredOrigins(t *testing.T) {
	const app = "https://app.example.com"
	env := testutil.New(t, func(c *config.Config) { c.CORSOrigins = []string{app} })

	res := env.DoWith(t, http.MethodOptions, "/api/v1/expenses", "", nil, withOrigin(app, true))
	if res.Code != http.StatusNoContent || res.Header().Get("Access-Control-Allow-Origin") != app {
		t.Fatalf("preflight = %d %v", res.Code, res.Header())
	}
	if !strings.Contains(res.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatalf("preflight must allow the Authorization header: %v", res.Header())
	}
	res = env.DoWith(t, http.MethodGet, "/api/v1/healthz", "", nil, withOrigin(app, false))
	if res.Header().Get("Access-Control-Allow-Origin") != app ||
		!strings.Contains(res.Header().Get("Access-Control-Expose-Headers"), "X-Next-Cursor") {
		t.Fatalf("simple request headers: %v", res.Header())
	}
	res = env.DoWith(t, http.MethodGet, "/api/v1/healthz", "", nil, withOrigin("https://other.example.com", false))
	if res.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("an unlisted origin was allowed")
	}
	if res.Header().Get("Vary") == "" || !strings.Contains(strings.Join(res.Header().Values("Vary"), ","), "Origin") {
		t.Fatalf("responses must Vary on Origin: %v", res.Header().Values("Vary"))
	}
}

func TestRequestIDIsReturnedAndLogged(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	env := testutil.New(t) // builds the router with the logger above
	u := env.Register(t, "Alice")
	res := env.DoWith(t, http.MethodGet, "/api/v1/expenses", u.Token, nil, func(r *http.Request) {
		r.Header.Set("X-Request-ID", "trace-abc-123")
	})
	if got := res.Header().Get("X-Request-ID"); got != "trace-abc-123" {
		t.Fatalf("X-Request-ID = %q, want the caller's", got)
	}
	gen := env.Do(t, http.MethodGet, "/api/v1/healthz", "", nil).Header().Get("X-Request-ID")
	if len(gen) < 8 {
		t.Fatalf("generated request id %q", gen)
	}

	var found bool
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var rec map[string]any
		if json.Unmarshal([]byte(line), &rec) != nil || rec["request_id"] != "trace-abc-123" {
			continue
		}
		found = true
		if rec["msg"] != "request" || rec["path"] != "/api/v1/expenses" || rec["status"] != 200.0 || rec["user_id"] != u.ID {
			t.Fatalf("access log line = %v", rec)
		}
	}
	if !found {
		t.Fatalf("no access log line for the request in:\n%s", buf.String())
	}
}

// dbErr logs the failure with the request's ID, so a 500 can be traced.
func TestDBErrorsAreLoggedWithRequestID(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	env := testutil.New(t)
	u := env.Register(t, "Alice")
	env.DB.Exec(`DROP TABLE expenses CASCADE`)
	res := env.DoWith(t, http.MethodPost, "/api/v1/expenses", u.Token,
		map[string]any{"date": "2026-12-01", "category": "Food", "amount": 10}, func(r *http.Request) {
			r.Header.Set("X-Request-ID", "trace-db-fail")
		})
	if res.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", res.Code)
	}
	for _, line := range strings.Split(buf.String(), "\n") {
		if strings.Contains(line, `"msg":"db error"`) && strings.Contains(line, `"request_id":"trace-db-fail"`) {
			return
		}
	}
	t.Fatalf("no db error log with the request id in:\n%s", buf.String())
}
