package server_test

import (
	"net/http"
	"testing"

	"github.com/MRashedHossain/pocket/internal/testutil"
)

type cat struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func createCat(t *testing.T, env *testutil.Env, token, kind, name string) cat {
	t.Helper()
	res := env.Do(t, http.MethodPost, "/api/v1/settings/categories", token, map[string]string{"name": name, "kind": kind})
	if res.Code != http.StatusCreated {
		t.Fatalf("create %s category %q: %d %s", kind, name, res.Code, res.Body)
	}
	var c cat
	res.JSON(t, &c)
	return c
}

func mustDo(t *testing.T, env *testutil.Env, method, path, token string, body any, want int) testutil.Response {
	t.Helper()
	res := env.Do(t, method, path, token, body)
	if res.Code != want {
		t.Fatalf("%s %s: want %d, got %d %s", method, path, want, res.Code, res.Body)
	}
	return res
}

type budget struct {
	Category string `json:"category"`
	Spent    int    `json:"spent"`
}

func TestRenameCategoryCascadesToEntriesAndBudgets(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	c := createCat(t, env, u.Token, "expense", "Snacks")
	mustDo(t, env, "POST", "/api/v1/expenses", u.Token, map[string]any{"date": "2026-12-02", "category": "Snacks", "amount": 300}, 201)
	mustDo(t, env, "POST", "/api/v1/budgets", u.Token, map[string]any{"category": "Snacks", "month": "2026-12", "limit": 1000}, 201)

	mustDo(t, env, "PATCH", "/api/v1/settings/categories/"+c.ID, u.Token, map[string]string{"name": "Treats"}, 200)

	var expenses []struct{ Category string }
	env.Do(t, "GET", "/api/v1/expenses?month=2026-12", u.Token, nil).JSON(t, &expenses)
	if len(expenses) != 1 || expenses[0].Category != "Treats" {
		t.Fatalf("expense not renamed: %+v", expenses)
	}
	var budgets []budget
	env.Do(t, "GET", "/api/v1/budgets?month=2026-12", u.Token, nil).JSON(t, &budgets)
	if len(budgets) != 1 || budgets[0].Category != "Treats" || budgets[0].Spent != 300 {
		t.Fatalf("budget not renamed or lost its spend: %+v", budgets)
	}
}

func TestRenameIncomeCategoryCascades(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	c := createCat(t, env, u.Token, "income", "Tutoring")
	mustDo(t, env, "POST", "/api/v1/income", u.Token, map[string]any{"date": "2026-12-02", "category": "Tutoring", "amount": 5000}, 201)
	mustDo(t, env, "PATCH", "/api/v1/income/categories/"+c.ID, u.Token, map[string]string{"name": "Teaching"}, 200)

	var items []struct{ Category string }
	env.Do(t, "GET", "/api/v1/income?month=2026-12", u.Token, nil).JSON(t, &items)
	if items[0].Category != "Teaching" {
		t.Fatalf("income not renamed: %+v", items)
	}
}

func TestCategoryNamesAreUniqueIgnoringCase(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	createCat(t, env, u.Token, "expense", "Snacks")

	mustDo(t, env, "POST", "/api/v1/settings/categories", u.Token, map[string]string{"name": "  snacks ", "kind": "expense"}, 409)
	mustDo(t, env, "POST", "/api/v1/expense-categories", u.Token, map[string]string{"name": "SNACKS"}, 409)
	// The same name in another kind, or for another user, is fine.
	createCat(t, env, u.Token, "income", "Snacks")
	createCat(t, env, env.Register(t, "Bob").Token, "expense", "Snacks")

	other := createCat(t, env, u.Token, "expense", "Drinks")
	mustDo(t, env, "PATCH", "/api/v1/settings/categories/"+other.ID, u.Token, map[string]string{"name": "snacks"}, 409)
	// Changing only the case of its own name is allowed.
	mustDo(t, env, "PATCH", "/api/v1/settings/categories/"+other.ID, u.Token, map[string]string{"name": "DRINKS"}, 200)
}

func TestDeleteInUseCategory(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	snacks := createCat(t, env, u.Token, "expense", "Snacks")
	treats := createCat(t, env, u.Token, "expense", "Treats")
	for i := 0; i < 2; i++ {
		mustDo(t, env, "POST", "/api/v1/expenses", u.Token, map[string]any{"date": "2026-12-02", "category": "Snacks", "amount": 100}, 201)
	}
	mustDo(t, env, "POST", "/api/v1/budgets", u.Token, map[string]any{"category": "Snacks", "month": "2026-12", "limit": 500}, 201)
	mustDo(t, env, "POST", "/api/v1/budgets", u.Token, map[string]any{"category": "Treats", "month": "2026-12", "limit": 900}, 201)

	res := mustDo(t, env, "DELETE", "/api/v1/settings/categories/"+snacks.ID, u.Token, nil, 409)
	var conflict struct {
		Error struct {
			Code  string `json:"code"`
			InUse int    `json:"inUse"`
		} `json:"error"`
	}
	res.JSON(t, &conflict)
	if conflict.Error.Code != "category_in_use" || conflict.Error.InUse != 3 {
		t.Fatalf("want category_in_use with inUse=3 (2 expenses + 1 budget), got %+v", conflict.Error)
	}

	mustDo(t, env, "DELETE", "/api/v1/settings/categories/"+snacks.ID+"?moveTo="+snacks.ID, u.Token, nil, 409)
	mustDo(t, env, "DELETE", "/api/v1/settings/categories/"+snacks.ID+"?moveTo=00000000-0000-0000-0000-000000000000", u.Token, nil, 400)
	mustDo(t, env, "DELETE", "/api/v1/settings/categories/"+snacks.ID+"?moveTo="+treats.ID, u.Token, nil, 204)

	var expenses []struct{ Category string }
	env.Do(t, "GET", "/api/v1/expenses?month=2026-12", u.Token, nil).JSON(t, &expenses)
	for _, e := range expenses {
		if e.Category != "Treats" {
			t.Fatalf("expense not moved: %+v", expenses)
		}
	}
	var budgets []budget
	env.Do(t, "GET", "/api/v1/budgets?month=2026-12", u.Token, nil).JSON(t, &budgets)
	if len(budgets) != 1 || budgets[0].Category != "Treats" || budgets[0].Spent != 200 {
		t.Fatalf("budgets after move: %+v (want one Treats budget, the target's, spent 200)", budgets)
	}
}

func TestDeleteUnusedCategory(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	c := createCat(t, env, u.Token, "debt", "Office")
	mustDo(t, env, "DELETE", "/api/v1/debt-categories/"+c.ID, u.Token, nil, 204)
	mustDo(t, env, "DELETE", "/api/v1/debt-categories/"+c.ID, u.Token, nil, 404)
}

func TestCannotTouchAnotherUsersCategory(t *testing.T) {
	env := testutil.New(t)
	alice, bob := env.Register(t, "Alice"), env.Register(t, "Bob")
	c := createCat(t, env, alice.Token, "expense", "Private")
	mustDo(t, env, "PATCH", "/api/v1/settings/categories/"+c.ID, bob.Token, map[string]string{"name": "Mine"}, 404)
	mustDo(t, env, "DELETE", "/api/v1/settings/categories/"+c.ID, bob.Token, nil, 404)
}

func TestRegisterSeedsDefaultCategories(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	for path, want := range map[string][]string{
		"/api/v1/expense-categories": {"Bills", "Food", "Groceries", "Health", "Other", "Shopping", "Transport"},
		"/api/v1/income/categories":  {"Freelance", "Other", "Salary"},
		"/api/v1/debt-categories":    {"Family", "Friends"},
	} {
		var cats []cat
		env.Do(t, "GET", path, u.Token, nil).JSON(t, &cats)
		if len(cats) != len(want) {
			t.Fatalf("%s: got %d categories %+v, want %v", path, len(cats), cats, want)
		}
		for i, c := range cats {
			if c.Name != want[i] {
				t.Fatalf("%s: got %+v, want %v (sorted)", path, cats, want)
			}
		}
	}
	var s struct {
		AutoOpenAddExpense bool `json:"autoOpenAddExpense"`
	}
	env.Do(t, "GET", "/api/v1/settings", u.Token, nil).JSON(t, &s)
	if !s.AutoOpenAddExpense {
		t.Fatal("autoOpenAddExpense should default to true")
	}
}
