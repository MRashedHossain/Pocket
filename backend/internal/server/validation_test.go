package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/MRashedHossain/pocket/internal/testutil"
)

// Every create and update must reject bad input with 400 and leave data alone.
func TestValidationRejectsBadInput(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")

	var exp, inc, bud, acc, debt, proj struct{ ID string }
	mustDo(t, env, "POST", "/api/v1/expenses", u.Token, map[string]any{"date": "2026-12-02", "category": "Food", "amount": 10}, 201).JSON(t, &exp)
	mustDo(t, env, "POST", "/api/v1/income", u.Token, map[string]any{"date": "2026-12-02", "category": "Salary", "amount": 10}, 201).JSON(t, &inc)
	mustDo(t, env, "POST", "/api/v1/budgets", u.Token, map[string]any{"category": "Food", "month": "2026-12", "limit": 10}, 201).JSON(t, &bud)
	mustDo(t, env, "POST", "/api/v1/accounts", u.Token, map[string]any{"name": "Wallet", "type": "cash"}, 201).JSON(t, &acc)
	mustDo(t, env, "POST", "/api/v1/debts", u.Token, map[string]any{"kind": "lent", "person": "K", "amount": 10}, 201).JSON(t, &debt)
	mustDo(t, env, "POST", "/api/v1/projects", u.Token, map[string]any{"name": "Trip"}, 201).JSON(t, &proj)

	cases := []struct {
		name, method, path string
		body               any
	}{
		{"expense malformed", "PATCH", "/api/v1/expenses/" + exp.ID, `{"amount":`},
		{"expense wrong type", "PATCH", "/api/v1/expenses/" + exp.ID, `{"amount":"ten"}`},
		{"expense blank category", "PATCH", "/api/v1/expenses/" + exp.ID, map[string]any{"category": "  "}},
		{"expense zero amount", "PATCH", "/api/v1/expenses/" + exp.ID, map[string]any{"amount": 0}},
		{"expense bad date", "PATCH", "/api/v1/expenses/" + exp.ID, map[string]any{"date": "02/12/2026"}},
		{"expense create missing amount", "POST", "/api/v1/expenses", map[string]any{"date": "2026-12-02", "category": "Food"}},
		{"expense long note", "POST", "/api/v1/expenses", map[string]any{"date": "2026-12-02", "category": "Food", "amount": 1, "note": strings.Repeat("x", 201)}},
		{"expense list bad month", "GET", "/api/v1/expenses?month=2026-13", nil},
		{"income blank category", "PATCH", "/api/v1/income/" + inc.ID, map[string]any{"category": ""}},
		{"income malformed", "PATCH", "/api/v1/income/" + inc.ID, `nope`},
		{"budget negative limit", "PATCH", "/api/v1/budgets/" + bud.ID, map[string]any{"limit": -1}},
		{"budget bad month", "PATCH", "/api/v1/budgets/" + bud.ID, map[string]any{"month": "Dec 2026"}},
		{"budget create bad month", "POST", "/api/v1/budgets", map[string]any{"category": "Bills", "month": "2026-1", "limit": 5}},
		{"budget create blank category", "POST", "/api/v1/budgets", map[string]any{"category": " ", "month": "2026-12", "limit": 5}},
		{"account blank name", "PATCH", "/api/v1/accounts/" + acc.ID, map[string]any{"name": ""}},
		{"account bad type", "PATCH", "/api/v1/accounts/" + acc.ID, map[string]any{"type": "crypto"}},
		{"debt blank person", "PATCH", "/api/v1/debts/" + debt.ID, map[string]any{"person": " "}},
		{"debt bad kind", "PATCH", "/api/v1/debts/" + debt.ID, map[string]any{"kind": "gift"}},
		{"project blank name", "PATCH", "/api/v1/projects/" + proj.ID, map[string]any{"name": ""}},
		{"project negative target", "PATCH", "/api/v1/projects/" + proj.ID, map[string]any{"target": -5}},
		{"contribution non-member", "POST", "/api/v1/projects/" + proj.ID + "/contributions", map[string]any{"member": "Stranger", "amount": 10, "txn": "T1"}},
		{"contribution blank txn", "POST", "/api/v1/projects/" + proj.ID + "/contributions", map[string]any{"member": "Alice", "amount": 10, "txn": " "}},
		{"settings bad density", "PATCH", "/api/v1/settings", map[string]any{"density": "Huge"}},
		{"settings blank currency", "PATCH", "/api/v1/settings", map[string]any{"currencySymbol": " "}},
		{"category blank name", "POST", "/api/v1/settings/categories", map[string]any{"name": " ", "kind": "expense"}},
		{"category bad kind", "POST", "/api/v1/settings/categories", map[string]any{"name": "X", "kind": "other"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := env.Do(t, tc.method, tc.path, u.Token, tc.body)
			if res.Code != http.StatusBadRequest {
				t.Fatalf("want 400, got %d %s", res.Code, res.Body)
			}
			var e struct {
				Error struct{ Code, Message string } `json:"error"`
			}
			res.JSON(t, &e)
			if e.Error.Code != "validation_error" || e.Error.Message == "" || strings.Contains(e.Error.Message, "Key: '") {
				t.Fatalf("want a readable validation_error, got %+v", e.Error)
			}
		})
	}

	var got struct {
		Category string `json:"category"`
		Amount   int    `json:"amount"`
	}
	env.Do(t, "GET", "/api/v1/expenses/"+exp.ID, u.Token, nil).JSON(t, &got)
	if got.Category != "Food" || got.Amount != 10 {
		t.Fatalf("rejected updates changed the expense: %+v", got)
	}
}

func TestFriendlyRequiredMessage(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	var e struct {
		Error struct{ Message string } `json:"error"`
	}
	mustDo(t, env, "POST", "/api/v1/debts", u.Token, map[string]any{"kind": "lent", "amount": 5}, 400).JSON(t, &e)
	if e.Error.Message != "person is required" {
		t.Fatalf("message = %q", e.Error.Message)
	}
}

func TestDuplicateBudgetConflicts(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	mustDo(t, env, "POST", "/api/v1/budgets", u.Token, map[string]any{"category": "Food", "month": "2026-12", "limit": 10}, 201)
	mustDo(t, env, "POST", "/api/v1/budgets", u.Token, map[string]any{"category": "Food", "month": "2026-12", "limit": 20}, 409)

	var other struct{ ID string }
	mustDo(t, env, "POST", "/api/v1/budgets", u.Token, map[string]any{"category": "Bills", "month": "2026-12", "limit": 10}, 201).JSON(t, &other)
	mustDo(t, env, "PATCH", "/api/v1/budgets/"+other.ID, u.Token, map[string]any{"category": "Food"}, 409)
	mustDo(t, env, "PATCH", "/api/v1/budgets/"+other.ID, u.Token, map[string]any{"limit": 50}, 200)
}

func TestEmptyNotesStayEmpty(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	var e, i struct{ Note string }
	mustDo(t, env, "POST", "/api/v1/expenses", u.Token, map[string]any{"date": "2026-12-02", "category": "Food", "amount": 1}, 201).JSON(t, &e)
	mustDo(t, env, "POST", "/api/v1/income", u.Token, map[string]any{"date": "2026-12-02", "category": "Salary", "amount": 1}, 201).JSON(t, &i)
	if e.Note != "" || i.Note != "" {
		t.Fatalf("notes should be empty, got expense %q income %q", e.Note, i.Note)
	}
	var stored []string
	env.DB.Raw(`SELECT note FROM expenses UNION ALL SELECT note FROM incomes`).Scan(&stored)
	for _, n := range stored {
		if n != "" {
			t.Fatalf("stored note %q, want empty", n)
		}
	}
}

func TestAPIContracts(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")

	var nf struct {
		Error struct{ Code string } `json:"error"`
	}
	mustDo(t, env, "GET", "/api/v1/nope", u.Token, nil, 404).JSON(t, &nf)
	if nf.Error.Code != "not_found" {
		t.Fatalf("unknown API route should use the error envelope, got %+v", nf)
	}

	var p struct{ ID string }
	mustDo(t, env, "POST", "/api/v1/projects", u.Token, map[string]any{"name": "Trip"}, 201).JSON(t, &p)
	mustDo(t, env, "POST", "/api/v1/projects/"+p.ID+"/members", u.Token, map[string]any{"name": "Karim"}, 201)
	mustDo(t, env, "POST", "/api/v1/projects/"+p.ID+"/members", u.Token, map[string]any{"name": "Karim"}, 200)

	var contrib struct{ Kind string }
	mustDo(t, env, "POST", "/api/v1/projects/"+p.ID+"/contributions", u.Token,
		map[string]any{"member": "Karim", "amount": 100, "txn": "T1"}, 201).JSON(t, &contrib)
	if contrib.Kind != "debit" {
		t.Fatalf("default contribution kind = %q, want debit", contrib.Kind)
	}

	var d map[string]any
	mustDo(t, env, "POST", "/api/v1/debts", u.Token, map[string]any{"kind": "lent", "person": "K", "amount": 5}, 201).JSON(t, &d)
	if d["note"] != "" {
		t.Fatalf("debt note should be an empty string, got %#v", d["note"])
	}
}
