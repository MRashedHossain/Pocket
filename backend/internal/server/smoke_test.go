package server_test

import (
	"net/http"
	"testing"

	"github.com/MRashedHossain/pocket/internal/testutil"
)

func TestSmokeRegisterCreateListExpense(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")

	res := env.Do(t, http.MethodPost, "/api/v1/expenses", u.Token, map[string]any{
		"date": "2026-12-02", "category": "Food", "amount": 250, "note": "Lunch", "method": "Cash",
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("create expense: %d %s", res.Code, res.Body)
	}

	res = env.Do(t, http.MethodGet, "/api/v1/expenses?month=2026-12", u.Token, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("list expenses: %d %s", res.Code, res.Body)
	}
	var items []struct {
		Category string `json:"category"`
		Amount   int    `json:"amount"`
	}
	res.JSON(t, &items)
	if len(items) != 1 || items[0].Category != "Food" || items[0].Amount != 250 {
		t.Fatalf("unexpected list: %+v", items)
	}
}

func TestUnauthenticatedRequestsAreRejected(t *testing.T) {
	env := testutil.New(t)
	if res := env.Do(t, http.MethodGet, "/api/v1/expenses", "", nil); res.Code != http.StatusUnauthorized {
		t.Fatalf("want 401, got %d", res.Code)
	}
}

func TestUsersAreIsolated(t *testing.T) {
	env := testutil.New(t)
	alice, bob := env.Register(t, "Alice"), env.Register(t, "Bob")
	env.Do(t, http.MethodPost, "/api/v1/expenses", alice.Token, map[string]any{"date": "2026-12-02", "category": "Food", "amount": 10})

	var items []any
	env.Do(t, http.MethodGet, "/api/v1/expenses?month=2026-12", bob.Token, nil).JSON(t, &items)
	if len(items) != 0 {
		t.Fatalf("bob sees alice's expenses: %v", items)
	}
}
