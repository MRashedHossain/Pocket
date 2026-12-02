package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/MRashedHossain/pocket/internal/config"
	"github.com/MRashedHossain/pocket/internal/testutil"
)

func from(ip string) func(*http.Request) {
	return func(r *http.Request) { r.RemoteAddr = ip + ":40000" }
}

func login(t *testing.T, env *testutil.Env, ip, email, password string) testutil.Response {
	t.Helper()
	return env.DoWith(t, "POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": password}, from(ip))
}

func TestLoginRateLimitedPerEmailAcrossIPs(t *testing.T) {
	env := testutil.New(t, func(c *config.Config) { c.LoginRatePerUser = 5 })
	u := env.Register(t, "Alice")

	for i := 0; i < 5; i++ {
		if res := login(t, env, fmt.Sprintf("198.51.100.%d", i), u.Email, "wrong"); res.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: want 401, got %d", i+1, res.Code)
		}
	}
	res := login(t, env, "198.51.100.99", "  "+u.Email+" ", "wrong") // new IP, same account (case/space-insensitive)
	if res.Code != http.StatusTooManyRequests || res.Header().Get("Retry-After") == "" {
		t.Fatalf("6th attempt: want 429 with Retry-After, got %d %v", res.Code, res.Header())
	}
	// Other accounts are unaffected.
	other := env.Register(t, "Bob")
	if res := login(t, env, "198.51.100.99", other.Email, other.Password); res.Code != http.StatusOK {
		t.Fatalf("other account: %d", res.Code)
	}
}

func TestAuthRateLimitedPerIP(t *testing.T) {
	env := testutil.New(t, func(c *config.Config) { c.AuthRatePerIP = 3 })
	for i := 0; i < 3; i++ {
		login(t, env, "203.0.113.7", fmt.Sprintf("nobody%d@example.com", i), "x")
	}
	if res := login(t, env, "203.0.113.7", "another@example.com", "x"); res.Code != http.StatusTooManyRequests {
		t.Fatalf("4th request from same IP: want 429, got %d", res.Code)
	}
	res := env.DoWith(t, "POST", "/api/v1/auth/register", "", map[string]string{"name": "X", "email": "x@example.com", "password": "secret-pass"}, from("203.0.113.7"))
	if res.Code != http.StatusTooManyRequests {
		t.Fatalf("register shares the per-IP budget: want 429, got %d", res.Code)
	}
	if res := login(t, env, "203.0.113.8", "another@example.com", "x"); res.Code != http.StatusUnauthorized {
		t.Fatalf("different IP: want 401, got %d", res.Code)
	}
}

func TestEmailsAreCaseInsensitive(t *testing.T) {
	env := testutil.New(t)
	reg := func(email string) testutil.Response {
		return env.Do(t, "POST", "/api/v1/auth/register", "", map[string]string{"name": "Alice", "email": email, "password": "secret-pass"})
	}
	var out struct {
		User struct{ Email string } `json:"user"`
	}
	mustDo(t, env, "POST", "/api/v1/auth/register", "", map[string]string{"name": "Alice", "email": " Alice@Example.COM ", "password": "secret-pass"}, 201).JSON(t, &out)
	if out.User.Email != "alice@example.com" {
		t.Fatalf("stored email = %q", out.User.Email)
	}
	if res := reg("alice@example.com"); res.Code != http.StatusConflict {
		t.Fatalf("same email, different case: want 409, got %d", res.Code)
	}
	if res := env.Login(t, "ALICE@example.com", "secret-pass"); res.Code != http.StatusOK {
		t.Fatalf("login with different case: %d", res.Code)
	}
	if res := env.Login(t, "nobody@example.com", "secret-pass"); res.Code != http.StatusUnauthorized {
		t.Fatalf("unknown email: want 401, got %d", res.Code)
	}
}

// Project members are free-text names, so there is no reason to let a
// signed-in user test whether an email has an account (review #13).
func TestUserLookupIsGone(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	if res := env.Do(t, "GET", "/api/v1/users/lookup?email="+u.Email, u.Token, nil); res.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", res.Code)
	}
}
