// Package testutil runs integration tests against a real Postgres.
//
// Point DATABASE_URL_TEST at any Postgres the tests may write to (CI uses a
// service container; `make test-backend` starts a throwaway one). Each test
// gets its own freshly migrated schema, dropped on cleanup, so tests are
// isolated and can run in parallel across packages without truncation.
package testutil

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/MRashedHossain/pocket/internal/config"
	"github.com/MRashedHossain/pocket/internal/db"
	"github.com/MRashedHossain/pocket/internal/server"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// TestSecret signs tokens in tests. Long enough to pass Config.Validate.
const TestSecret = "test-secret-0123456789abcdef0123456789abcdef"

// Env bundles a migrated database and the router wired to it.
type Env struct {
	DB     *gorm.DB
	Router *gin.Engine
	Config *config.Config

	counterOnce sync.Once
	counting    atomic.Bool
	queries     atomic.Int64
}

// New returns an Env backed by a fresh schema. The test is skipped when
// DATABASE_URL_TEST is unset, unless CI is set, in which case it fails so a
// misconfigured pipeline can't pass by skipping everything.
// Options tweak the config (e.g. enable rate limits) before the router is built.
func New(t *testing.T, opts ...func(*config.Config)) *Env {
	t.Helper()
	base := os.Getenv("DATABASE_URL_TEST")
	if base == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("DATABASE_URL_TEST must be set in CI")
		}
		t.Skip("DATABASE_URL_TEST not set; run `make test-backend` to start a throwaway Postgres")
	}

	schema := "t_" + randHex(8)
	admin, err := gorm.Open(postgres.Open(base), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	if err := admin.Exec(`CREATE SCHEMA ` + schema).Error; err != nil {
		t.Fatalf("create schema: %v", err)
	}

	database, err := db.Connect(withSearchPath(t, base, schema))
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := database.DB(); err == nil {
			sqlDB.Close()
		}
		admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
		if sqlDB, err := admin.DB(); err == nil {
			sqlDB.Close()
		}
	})

	gin.SetMode(gin.TestMode)
	cfg := &config.Config{
		SecretKey:                TestSecret,
		AccessTokenExpireMinutes: 60,
		BcryptCost:               bcrypt.MinCost,
		CacheTTL:                 0, // tests read their own writes immediately
		// Rate limits are off unless a test turns them on.
	}
	for _, o := range opts {
		o(cfg)
	}
	return &Env{DB: database, Router: server.NewRouter(cfg, database), Config: cfg}
}

func withSearchPath(t *testing.T, dsn, schema string) string {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse DATABASE_URL_TEST: %v", err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Response wraps a recorded response with JSON helpers.
type Response struct {
	*httptest.ResponseRecorder
}

// JSON decodes the body into v, failing the test on error.
func (r Response) JSON(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body.Bytes(), v); err != nil {
		t.Fatalf("decode %q: %v", r.Body.String(), err)
	}
}

// Do sends a request through the router. body may be nil, a string, or any
// value that is marshalled as JSON. token may be empty.
func (e *Env) Do(t *testing.T, method, path, token string, body any) Response {
	t.Helper()
	return e.DoWith(t, method, path, token, body, nil)
}

// DoWith is Do with a hook to adjust the request (e.g. its RemoteAddr).
func (e *Env) DoWith(t *testing.T, method, path, token string, body any, mod func(*http.Request)) Response {
	t.Helper()
	var buf *bytes.Reader
	switch b := body.(type) {
	case nil:
		buf = bytes.NewReader(nil)
	case string:
		buf = bytes.NewReader([]byte(b))
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		buf = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if mod != nil {
		mod(req)
	}
	rec := httptest.NewRecorder()
	e.Router.ServeHTTP(rec, req)
	return Response{rec}
}

// User is a registered account usable in tests.
type User struct {
	ID, Name, Email, Password, Token string
}

// Register creates an account through the API and returns its token.
func (e *Env) Register(t *testing.T, name string) User {
	t.Helper()
	u := User{Name: name, Email: strings.ToLower(name) + "-" + randHex(4) + "@example.com", Password: "secret-pass"}
	res := e.Do(t, http.MethodPost, "/api/v1/auth/register", "", map[string]string{
		"name": u.Name, "email": u.Email, "password": u.Password,
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", res.Code, res.Body)
	}
	var out struct {
		Token string              `json:"token"`
		User  struct{ ID string } `json:"user"`
	}
	res.JSON(t, &out)
	u.Token, u.ID = out.Token, out.User.ID
	return u
}

// Login returns the response of POST /auth/login.
func (e *Env) Login(t *testing.T, email, password string) Response {
	t.Helper()
	return e.Do(t, http.MethodPost, "/api/v1/auth/login", "", map[string]string{"email": email, "password": password})
}

// CountQueries runs f and returns how many SQL statements it sent to the
// database (reads and writes, including the auth middleware's user lookup).
// Use it to check that an endpoint's query count doesn't grow with its data.
func (e *Env) CountQueries(t *testing.T, f func()) int {
	t.Helper()
	e.counterOnce.Do(func() {
		inc := func(*gorm.DB) {
			if e.counting.Load() {
				e.queries.Add(1)
			}
		}
		cb := e.DB.Callback()
		for _, err := range []error{
			cb.Query().Before("gorm:query").Register("testutil:count", inc),
			cb.Row().Before("gorm:row").Register("testutil:count", inc),
			cb.Raw().Before("gorm:raw").Register("testutil:count", inc),
			cb.Create().Before("gorm:create").Register("testutil:count", inc),
			cb.Update().Before("gorm:update").Register("testutil:count", inc),
			cb.Delete().Before("gorm:delete").Register("testutil:count", inc),
		} {
			if err != nil {
				t.Fatalf("register query counter: %v", err)
			}
		}
	})
	e.queries.Store(0)
	e.counting.Store(true)
	defer e.counting.Store(false)
	f()
	return int(e.queries.Load())
}
