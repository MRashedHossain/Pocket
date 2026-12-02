package server_test

import (
	"net/http"
	"testing"

	"github.com/MRashedHossain/pocket/internal/testutil"
)

type meResponse struct {
	Token string `json:"token"`
	User  struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"user"`
}

func TestUpdateMeNameKeepsPassword(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")

	res := env.Do(t, http.MethodPatch, "/api/v1/auth/me", u.Token, map[string]string{"name": "  Alice B.  "})
	if res.Code != http.StatusOK {
		t.Fatalf("update: %d %s", res.Code, res.Body)
	}
	if res := env.Login(t, u.Email, u.Password); res.Code != http.StatusOK {
		t.Fatalf("login with old password after rename: %d %s", res.Code, res.Body)
	}
	var out meResponse
	res.JSON(t, &out)
	if out.User.Name != "Alice B." || out.User.Email != u.Email {
		t.Fatalf("unexpected user: %+v", out.User)
	}
}

func TestUpdateMeKeepsCreatedAt(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	var before string
	env.DB.Raw(`SELECT created_at::text FROM users WHERE id = ?`, u.ID).Scan(&before)

	env.Do(t, http.MethodPatch, "/api/v1/auth/me", u.Token, map[string]string{"name": "New"})

	var after string
	env.DB.Raw(`SELECT created_at::text FROM users WHERE id = ?`, u.ID).Scan(&after)
	if before != after {
		t.Fatalf("created_at changed: %s -> %s", before, after)
	}
}

func TestUpdateMeReturnsFreshToken(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")

	var out meResponse
	env.Do(t, http.MethodPatch, "/api/v1/auth/me", u.Token, map[string]string{"name": "Renamed"}).JSON(t, &out)
	if out.Token == "" {
		t.Fatal("expected a new token in the response")
	}

	var me struct{ Name string }
	env.Do(t, http.MethodGet, "/api/v1/auth/me", out.Token, nil).JSON(t, &me)
	if me.Name != "Renamed" {
		t.Fatalf("GET /auth/me with new token: name = %q", me.Name)
	}
}

func TestUpdateMeEmailNormalisedAndConflict(t *testing.T) {
	env := testutil.New(t)
	alice, bob := env.Register(t, "Alice"), env.Register(t, "Bob")

	res := env.Do(t, http.MethodPatch, "/api/v1/auth/me", alice.Token, map[string]string{"email": bob.Email})
	if res.Code != http.StatusConflict {
		t.Fatalf("taken email: want 409, got %d %s", res.Code, res.Body)
	}

	var out meResponse
	res = env.Do(t, http.MethodPatch, "/api/v1/auth/me", alice.Token, map[string]string{"email": "  New.Alice@Example.COM "})
	if res.Code != http.StatusOK {
		t.Fatalf("update email: %d %s", res.Code, res.Body)
	}
	res.JSON(t, &out)
	if out.User.Email != "new.alice@example.com" {
		t.Fatalf("email not normalised: %q", out.User.Email)
	}
	if res := env.Login(t, "new.alice@example.com", alice.Password); res.Code != http.StatusOK {
		t.Fatalf("login with new email: %d %s", res.Code, res.Body)
	}
}

func TestUpdateMePassword(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")

	if res := env.Do(t, http.MethodPatch, "/api/v1/auth/me", u.Token, map[string]string{"password": "123"}); res.Code != http.StatusBadRequest {
		t.Fatalf("short password: want 400, got %d", res.Code)
	}
	if res := env.Do(t, http.MethodPatch, "/api/v1/auth/me", u.Token, map[string]string{"password": "brand-new-pass"}); res.Code != http.StatusOK {
		t.Fatalf("change password: %d %s", res.Code, res.Body)
	}
	if res := env.Login(t, u.Email, "brand-new-pass"); res.Code != http.StatusOK {
		t.Fatalf("login with new password: %d", res.Code)
	}
	if res := env.Login(t, u.Email, u.Password); res.Code != http.StatusUnauthorized {
		t.Fatalf("old password should fail: %d", res.Code)
	}
}

func TestUpdateMeValidation(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	cases := map[string]any{
		"blank name":    map[string]string{"name": "   "},
		"invalid email": map[string]string{"email": "not-an-email"},
		"malformed":     `{"name":`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if res := env.Do(t, http.MethodPatch, "/api/v1/auth/me", u.Token, body); res.Code != http.StatusBadRequest {
				t.Fatalf("want 400, got %d %s", res.Code, res.Body)
			}
		})
	}
	if res := env.Login(t, u.Email, u.Password); res.Code != http.StatusOK {
		t.Fatalf("rejected updates must not change the account: %d", res.Code)
	}
}
