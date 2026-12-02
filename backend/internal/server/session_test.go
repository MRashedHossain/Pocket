package server_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/MRashedHossain/pocket/internal/cache"
	"github.com/MRashedHossain/pocket/internal/config"
	"github.com/MRashedHossain/pocket/internal/server"
	"github.com/MRashedHossain/pocket/internal/testutil"
	"github.com/golang-jwt/jwt/v5"
)

const meURL = "/api/v1/auth/me"

func status(t *testing.T, env *testutil.Env, token string) int {
	t.Helper()
	return env.Do(t, http.MethodGet, meURL, token, nil).Code
}

// restart simulates a server restart: a new router over the same database,
// with nothing left in process memory for this user.
func restart(env *testutil.Env, userID string) {
	cache.BustUser(userID)
	env.Router = server.NewRouter(env.Config, env.DB)
}

func TestTokenCarriesOnlySubJtiVer(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	payload, err := base64.RawURLEncoding.DecodeString(strings.Split(u.Token, ".")[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	json.Unmarshal(payload, &claims)
	var keys []string
	for k := range claims {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if got := strings.Join(keys, ","); got != "exp,iat,jti,sub,ver" {
		t.Fatalf("claims = %s, want exp,iat,jti,sub,ver", got)
	}
	if claims["sub"] != u.ID || claims["ver"] != 0.0 {
		t.Fatalf("claims %v", claims)
	}
	if exp := time.Unix(int64(claims["exp"].(float64)), 0); time.Until(exp) > 25*time.Hour {
		t.Fatalf("token lives until %v, want about a day", exp)
	}
}

func TestLogoutEndsEveryTokenEvenAfterRestart(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	other := env.Login(t, u.Email, u.Password) // a second device
	var second struct{ Token string }
	other.JSON(t, &second)

	if status(t, env, u.Token) != http.StatusOK || status(t, env, second.Token) != http.StatusOK {
		t.Fatal("fresh tokens should work")
	}
	mustDo(t, env, http.MethodPost, "/api/v1/auth/logout", u.Token, nil, http.StatusNoContent)
	for _, tok := range []string{u.Token, second.Token} {
		if got := status(t, env, tok); got != http.StatusUnauthorized {
			t.Fatalf("after logout: %d, want 401", got)
		}
	}
	restart(env, u.ID)
	if got := status(t, env, u.Token); got != http.StatusUnauthorized {
		t.Fatalf("after restart: %d, want 401 (the old in-memory blacklist forgot logouts)", got)
	}
	// Signing in again works.
	var again struct{ Token string }
	env.Login(t, u.Email, u.Password).JSON(t, &again)
	if status(t, env, again.Token) != http.StatusOK {
		t.Fatal("new login after logout should work")
	}
}

func TestPasswordChangeEndsOtherSessions(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	var out struct{ Token string }
	mustDo(t, env, http.MethodPatch, meURL, u.Token, map[string]any{"password": "brand-new-pass"}, http.StatusOK).JSON(t, &out)
	if got := status(t, env, u.Token); got != http.StatusUnauthorized {
		t.Fatalf("old token after password change: %d, want 401", got)
	}
	if got := status(t, env, out.Token); got != http.StatusOK {
		t.Fatalf("token from the change: %d, want 200", got)
	}
	// A name change alone doesn't sign anyone out, and shows up at once.
	mustDo(t, env, http.MethodPatch, meURL, out.Token, map[string]any{"name": "Alicia"}, http.StatusOK)
	var me struct{ Name string }
	mustDo(t, env, http.MethodGet, meURL, out.Token, nil, http.StatusOK).JSON(t, &me)
	if me.Name != "Alicia" {
		t.Fatalf("name %q, want Alicia (read from the database, not the token)", me.Name)
	}
}

func TestDeletedUserTokenIsRejected(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	if err := env.DB.Exec(`DELETE FROM users WHERE id = ?`, u.ID).Error; err != nil {
		t.Fatal(err)
	}
	cache.BustUser(u.ID)
	if got := status(t, env, u.Token); got != http.StatusUnauthorized {
		t.Fatalf("deleted user: %d, want 401", got)
	}
	if got := env.Do(t, http.MethodGet, "/api/v1/expenses", u.Token, nil).Code; got != http.StatusUnauthorized {
		t.Fatalf("deleted user on data route: %d, want 401", got)
	}
}

func TestMeReissuesAWorkingToken(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	var me struct{ ID, Token string }
	mustDo(t, env, http.MethodGet, meURL, u.Token, nil, http.StatusOK).JSON(t, &me)
	if me.ID != u.ID || me.Token == "" || me.Token == u.Token {
		t.Fatalf("me = %+v", me)
	}
	if status(t, env, me.Token) != http.StatusOK {
		t.Fatal("re-issued token rejected")
	}
}

func sign(t *testing.T, method jwt.SigningMethod, key any, claims jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestBadTokensAreRejected(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	good := jwt.MapClaims{"sub": u.ID, "ver": 0, "exp": time.Now().Add(time.Hour).Unix()}
	cases := map[string]string{
		"wrong key":  sign(t, jwt.SigningMethodHS256, []byte("another-secret-0123456789abcdef0123456789"), good),
		"alg none":   sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, good),
		"expired":    sign(t, jwt.SigningMethodHS256, []byte(testutil.TestSecret), jwt.MapClaims{"sub": u.ID, "ver": 0, "exp": time.Now().Add(-time.Minute).Unix()}),
		"no expiry":  sign(t, jwt.SigningMethodHS256, []byte(testutil.TestSecret), jwt.MapClaims{"sub": u.ID, "ver": 0}),
		"no subject": sign(t, jwt.SigningMethodHS256, []byte(testutil.TestSecret), jwt.MapClaims{"ver": 0, "exp": time.Now().Add(time.Hour).Unix()}),
		"stale ver":  sign(t, jwt.SigningMethodHS256, []byte(testutil.TestSecret), jwt.MapClaims{"sub": u.ID, "ver": 7, "exp": time.Now().Add(time.Hour).Unix()}),
		"garbage":    "not.a.token",
	}
	for name, tok := range cases {
		if got := status(t, env, tok); got != http.StatusUnauthorized {
			t.Errorf("%s: %d, want 401", name, got)
		}
	}
}

// Tokens issued before this change carry name/email and no ver. They keep
// working (as version 0) until the user next logs out, so a deploy doesn't
// sign everybody out.
func TestPreviousTokenFormatStillWorksUntilLogout(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	old := sign(t, jwt.SigningMethodHS256, []byte(testutil.TestSecret), jwt.MapClaims{
		"sub": u.ID, "name": "Alice", "email": u.Email, "exp": time.Now().Add(time.Hour).Unix(),
	})
	if got := status(t, env, old); got != http.StatusOK {
		t.Fatalf("old-format token: %d, want 200", got)
	}
	mustDo(t, env, http.MethodPost, "/api/v1/auth/logout", u.Token, nil, http.StatusNoContent)
	if got := status(t, env, old); got != http.StatusUnauthorized {
		t.Fatalf("old-format token after logout: %d, want 401", got)
	}
}

// With the user cache on (production), a logout still takes effect at once.
func TestLogoutIsImmediateWithUserCache(t *testing.T) {
	env := testutil.New(t, func(c *config.Config) { c.CacheTTL = time.Minute })
	u := env.Register(t, "Alice")
	status(t, env, u.Token) // warms the cache
	mustDo(t, env, http.MethodPost, "/api/v1/auth/logout", u.Token, nil, http.StatusNoContent)
	if got := status(t, env, u.Token); got != http.StatusUnauthorized {
		t.Fatalf("cached user after logout: %d, want 401", got)
	}
}
