package server_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/MRashedHossain/pocket/internal/testutil"
)

// queriesFor counts the SQL statements one GET sends, after checking it works.
func queriesFor(t *testing.T, env *testutil.Env, token, path string) int {
	t.Helper()
	return env.CountQueries(t, func() { mustDo(t, env, http.MethodGet, path, token, nil, http.StatusOK) })
}

func addBudgets(t *testing.T, env *testutil.Env, token string, from, to int) {
	t.Helper()
	for i := from; i < to; i++ {
		cat := fmt.Sprintf("Cat%02d", i)
		mustDo(t, env, http.MethodPost, "/api/v1/budgets", token, map[string]any{"category": cat, "month": "2026-12", "limit": 1000}, http.StatusCreated)
		mustDo(t, env, http.MethodPost, "/api/v1/expenses", token, map[string]any{"date": "2026-12-10", "category": cat, "amount": 100}, http.StatusCreated)
	}
}

// Review #14: budgets used to run one SUM per budget.
func TestBudgetEndpointsRunConstantQueries(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	paths := []string{"/api/v1/budgets?month=2026-12", "/api/v1/budgets", "/api/v1/budgets/summary?month=2026-12"}

	addBudgets(t, env, u.Token, 0, 1)
	one := map[string]int{}
	for _, p := range paths {
		if one[p] = queriesFor(t, env, u.Token, p); one[p] < 1 {
			t.Fatalf("%s: counted %d queries; the counter isn't seeing them", p, one[p])
		}
	}
	addBudgets(t, env, u.Token, 1, 50)
	for _, p := range paths {
		if many := queriesFor(t, env, u.Token, p); many != one[p] {
			t.Errorf("%s: %d queries for 1 budget, %d for 50", p, one[p], many)
		}
	}
}

func TestBudgetSpentCoversExactlyItsMonth(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	for _, d := range []struct {
		date   string
		amount int
	}{{"2026-11-30", 1}, {"2026-12-01", 10}, {"2026-12-31", 100}, {"2027-01-01", 1000}} {
		mustDo(t, env, http.MethodPost, "/api/v1/expenses", u.Token, map[string]any{"date": d.date, "category": "Food", "amount": d.amount}, http.StatusCreated)
	}
	mustDo(t, env, http.MethodPost, "/api/v1/expenses", u.Token, map[string]any{"date": "2026-12-15", "category": "Transport", "amount": 5000}, http.StatusCreated)
	var b struct {
		ID        string
		Spent     int
		Remaining int
	}
	mustDo(t, env, http.MethodPost, "/api/v1/budgets", u.Token, map[string]any{"category": "Food", "month": "2026-12", "limit": 200}, http.StatusCreated).JSON(t, &b)
	if b.Spent != 110 || b.Remaining != 90 {
		t.Fatalf("created budget: spent %d remaining %d, want 110 / 90", b.Spent, b.Remaining)
	}

	var usage struct {
		Budget   struct{ Spent int }
		Spent    int
		Expenses []any
	}
	mustDo(t, env, http.MethodGet, "/api/v1/budgets/"+b.ID+"/usage", u.Token, nil, http.StatusOK).JSON(t, &usage)
	if usage.Spent != 110 || usage.Budget.Spent != 110 || len(usage.Expenses) != 2 {
		t.Fatalf("usage: %+v", usage)
	}
	// Usage reads the budget and its expenses: it doesn't sum them again.
	if n := queriesFor(t, env, u.Token, "/api/v1/budgets/"+b.ID+"/usage"); n > 3 {
		t.Errorf("usage ran %d queries, want at most 3 (auth, budget, expenses)", n)
	}
}

func addDebts(t *testing.T, env *testutil.Env, token string, from, to int) {
	t.Helper()
	for i := from; i < to; i++ {
		var d struct{ ID string }
		mustDo(t, env, http.MethodPost, "/api/v1/debts", token, map[string]any{
			"kind": []string{"lent", "borrowed"}[i%2], "person": fmt.Sprintf("P%02d", i), "amount": 500,
			"due": "2020-01-01",
		}, http.StatusCreated).JSON(t, &d)
		mustDo(t, env, http.MethodPost, "/api/v1/debts/"+d.ID+"/payments", token, map[string]any{"amount": 100}, http.StatusCreated)
	}
}

// Review #15: debts used to run one payment SUM per debt.
func TestDebtEndpointsRunConstantQueries(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	paths := []string{"/api/v1/debts", "/api/v1/debts/summary", "/api/v1/debts/overdue", "/api/v1/debts/upcoming"}

	addDebts(t, env, u.Token, 0, 1)
	one := map[string]int{}
	for _, p := range paths {
		if one[p] = queriesFor(t, env, u.Token, p); one[p] < 1 {
			t.Fatalf("%s: counted %d queries; the counter isn't seeing them", p, one[p])
		}
	}
	addDebts(t, env, u.Token, 1, 30)
	for _, p := range paths {
		if many := queriesFor(t, env, u.Token, p); many != one[p] {
			t.Errorf("%s: %d queries for 1 debt, %d for 30", p, one[p], many)
		}
	}

	var list []struct{ PaidAmount, Remaining int }
	mustDo(t, env, http.MethodGet, "/api/v1/debts", u.Token, nil, http.StatusOK).JSON(t, &list)
	for _, d := range list {
		if d.PaidAmount != 100 || d.Remaining != 400 {
			t.Fatalf("debt totals wrong: %+v", d)
		}
	}
	var sum struct{ TotalLent, TotalLentPaid, TotalBorrowed, TotalBorrowedPaid, OpenCount, NetOwed int }
	mustDo(t, env, http.MethodGet, "/api/v1/debts/summary", u.Token, nil, http.StatusOK).JSON(t, &sum)
	if sum.TotalLent != 15*500 || sum.TotalLentPaid != 15*100 || sum.TotalBorrowed != 15*500 ||
		sum.TotalBorrowedPaid != 15*100 || sum.OpenCount != 30 || sum.NetOwed != 0 {
		t.Fatalf("summary: %+v", sum)
	}
}
