package server_test

import (
	"net/http"
	"testing"

	"github.com/MRashedHossain/pocket/internal/testutil"
)

// With the database gone, writes and reads must fail visibly (500) instead
// of answering 201/200 with data that was never stored or an empty list.
func TestDatabaseFailuresReturn500(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	sqlDB, _ := env.DB.DB()
	sqlDB.Close()

	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/api/v1/expenses", map[string]any{"date": "2026-12-02", "category": "Food", "amount": 10}},
		{"GET", "/api/v1/expenses?month=2026-12", nil},
		{"GET", "/api/v1/dashboard?month=2026-12", nil},
		{"GET", "/api/v1/debts", nil},
		{"GET", "/api/v1/budgets?month=2026-12", nil},
		{"POST", "/api/v1/settings/categories", map[string]any{"name": "X", "kind": "expense"}},
	} {
		res := env.Do(t, tc.method, tc.path, u.Token, tc.body)
		if res.Code != http.StatusInternalServerError {
			t.Errorf("%s %s with DB down: want 500, got %d %s", tc.method, tc.path, res.Code, res.Body)
		}
	}
}
