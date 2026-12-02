package server_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/MRashedHossain/pocket/internal/testutil"
)

func newDebt(t *testing.T, env *testutil.Env, token string, amount int) string {
	t.Helper()
	var d struct{ ID string }
	mustDo(t, env, "POST", "/api/v1/debts", token, map[string]any{"kind": "lent", "person": "Karim", "amount": amount}, 201).JSON(t, &d)
	return d.ID
}

type debtState struct {
	PaidAmount int  `json:"paidAmount"`
	Remaining  int  `json:"remaining"`
	Settled    bool `json:"settled"`
}

func getDebt(t *testing.T, env *testutil.Env, token, id string) debtState {
	t.Helper()
	var d debtState
	mustDo(t, env, "GET", "/api/v1/debts/"+id, token, nil, 200).JSON(t, &d)
	return d
}

func TestConcurrentPaymentsCannotOverpay(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	id := newDebt(t, env, u.Token, 1000)

	const n = 10
	codes := make([]int, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			codes[i] = env.Do(t, "POST", "/api/v1/debts/"+id+"/payments", u.Token, map[string]any{"amount": 1000}).Code
		}(i)
	}
	close(start)
	wg.Wait()

	ok, rejected := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusCreated:
			ok++
		case http.StatusBadRequest:
			rejected++
		}
	}
	if ok != 1 || rejected != n-1 {
		t.Fatalf("want 1 success and %d rejections, got codes %v", n-1, codes)
	}
	if d := getDebt(t, env, u.Token, id); d.PaidAmount != 1000 || d.Remaining != 0 || !d.Settled {
		t.Fatalf("debt after payments: %+v", d)
	}
}

func TestPaymentSettlesAndDeleteReopens(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	id := newDebt(t, env, u.Token, 500)

	mustDo(t, env, "POST", "/api/v1/debts/"+id+"/payments", u.Token, map[string]any{"amount": 200}, 201)
	mustDo(t, env, "POST", "/api/v1/debts/"+id+"/payments", u.Token, map[string]any{"amount": 301}, 400)
	var p struct{ ID string }
	mustDo(t, env, "POST", "/api/v1/debts/"+id+"/payments", u.Token, map[string]any{"amount": 300}, 201).JSON(t, &p)
	if d := getDebt(t, env, u.Token, id); !d.Settled {
		t.Fatalf("exact payment should settle: %+v", d)
	}

	mustDo(t, env, "DELETE", "/api/v1/debts/"+id+"/payments/"+p.ID, u.Token, nil, 204)
	if d := getDebt(t, env, u.Token, id); d.Settled || d.Remaining != 300 {
		t.Fatalf("deleting a payment should reopen: %+v", d)
	}
	mustDo(t, env, "DELETE", "/api/v1/debts/"+id+"/payments/"+p.ID, u.Token, nil, 404)
}

func TestDebtAmountCannotDropBelowPaid(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	id := newDebt(t, env, u.Token, 500)
	mustDo(t, env, "POST", "/api/v1/debts/"+id+"/payments", u.Token, map[string]any{"amount": 400}, 201)
	mustDo(t, env, "PATCH", "/api/v1/debts/"+id, u.Token, map[string]any{"amount": 300}, 400)
	mustDo(t, env, "PATCH", "/api/v1/debts/"+id, u.Token, map[string]any{"amount": 400}, 200)
}
