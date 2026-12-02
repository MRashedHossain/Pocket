package server_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/MRashedHossain/pocket/internal/testutil"
)

func createDebt(t *testing.T, env *testutil.Env, token, person string, due time.Time) {
	t.Helper()
	res := env.Do(t, http.MethodPost, "/api/v1/debts", token, map[string]any{
		"kind": "lent", "person": person, "amount": 100, "due": due.Format("2006-01-02"),
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("create debt: %d %s", res.Code, res.Body)
	}
}

func debtPeople(t *testing.T, env *testutil.Env, token, path string) map[string]bool {
	t.Helper()
	var out []struct{ Person string }
	res := env.Do(t, http.MethodGet, path, token, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, res.Code, res.Body)
	}
	res.JSON(t, &out)
	set := map[string]bool{}
	for _, d := range out {
		set[d.Person] = true
	}
	return set
}

func TestDebtDueDateBoundaries(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	today := time.Now()

	createDebt(t, env, u.Token, "yesterday", today.AddDate(0, 0, -1))
	createDebt(t, env, u.Token, "today", today)
	createDebt(t, env, u.Token, "in7days", today.AddDate(0, 0, 7))
	createDebt(t, env, u.Token, "in8days", today.AddDate(0, 0, 8))

	upcoming := debtPeople(t, env, u.Token, "/api/v1/debts/upcoming")
	overdue := debtPeople(t, env, u.Token, "/api/v1/debts/overdue")

	want := map[string][2]bool{ // person -> {upcoming, overdue}
		"yesterday": {false, true},
		"today":     {true, false},
		"in7days":   {true, false},
		"in8days":   {false, false},
	}
	for person, w := range want {
		if upcoming[person] != w[0] {
			t.Errorf("%s: upcoming = %v, want %v", person, upcoming[person], w[0])
		}
		if overdue[person] != w[1] {
			t.Errorf("%s: overdue = %v, want %v", person, overdue[person], w[1])
		}
	}
}

func TestSettledDebtsAreNeverUpcomingOrOverdue(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	createDebt(t, env, u.Token, "paid", time.Now().AddDate(0, 0, -3))

	var list []struct{ ID string }
	env.Do(t, http.MethodGet, "/api/v1/debts", u.Token, nil).JSON(t, &list)
	env.Do(t, http.MethodPatch, "/api/v1/debts/"+list[0].ID, u.Token, map[string]any{"settled": true})

	if debtPeople(t, env, u.Token, "/api/v1/debts/overdue")["paid"] {
		t.Fatal("settled debt listed as overdue")
	}
}
