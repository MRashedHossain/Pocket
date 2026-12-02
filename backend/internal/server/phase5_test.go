package server_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/MRashedHossain/pocket/internal/config"
	"github.com/MRashedHossain/pocket/internal/testutil"
)

const nextCursor = "X-Next-Cursor"

func acceptGzip(r *http.Request) { r.Header.Set("Accept-Encoding", "gzip") }

// ── 5.3 gzip ─────────────────────────────────────────────────────────────────

func TestGzipCompressesJSONButNot204(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	var e struct{ ID string }
	mustDo(t, env, http.MethodPost, "/api/v1/expenses", u.Token, map[string]any{"date": "2026-12-02", "category": "Food", "amount": 10}, http.StatusCreated).JSON(t, &e)

	res := env.DoWith(t, http.MethodGet, "/api/v1/expenses?month=2026-12", u.Token, nil, acceptGzip)
	if res.Code != http.StatusOK || res.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("list: %d, Content-Encoding %q", res.Code, res.Header().Get("Content-Encoding"))
	}
	zr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatalf("gzip body: %v", err)
	}
	var items []any
	if err := json.NewDecoder(zr).Decode(&items); err != nil || len(items) != 1 {
		t.Fatalf("decoded %v, %v", items, err)
	}

	res = env.DoWith(t, http.MethodDelete, "/api/v1/expenses/"+e.ID, u.Token, nil, acceptGzip)
	if res.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", res.Code)
	}
	if ce := res.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("204 has Content-Encoding %q", ce)
	}
	if res.Body.Len() != 0 {
		t.Fatalf("204 has a %d-byte body", res.Body.Len())
	}
}

func TestGzipLeavesImagesAnd304Alone(t *testing.T) {
	dir := t.TempDir()
	png := []byte("\x89PNG\r\n\x1a\n" + string(bytes.Repeat([]byte{0}, 2048)))
	os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>Pocket</title>"+string(bytes.Repeat([]byte("x"), 2048))), 0o644)
	os.WriteFile(filepath.Join(dir, "favicon.png"), png, 0o644)
	env := testutil.New(t, func(c *config.Config) { c.StaticDir = dir })

	res := env.DoWith(t, http.MethodGet, "/favicon.png", "", nil, acceptGzip)
	if res.Code != http.StatusOK || res.Header().Get("Content-Encoding") != "" {
		t.Fatalf("png: %d, Content-Encoding %q", res.Code, res.Header().Get("Content-Encoding"))
	}
	if !bytes.Equal(res.Body.Bytes(), png) {
		t.Fatal("png body changed")
	}

	res = env.DoWith(t, http.MethodGet, "/", "", nil, acceptGzip)
	if res.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("html not compressed: %v", res.Header())
	}
	lastMod := res.Header().Get("Last-Modified")
	res = env.DoWith(t, http.MethodGet, "/", "", nil, func(r *http.Request) {
		acceptGzip(r)
		r.Header.Set("If-Modified-Since", lastMod)
	})
	if res.Code != http.StatusNotModified {
		t.Fatalf("want 304, got %d", res.Code)
	}
	if ce := res.Header().Get("Content-Encoding"); ce != "" || res.Body.Len() != 0 {
		t.Fatalf("304 has Content-Encoding %q and %d body bytes", ce, res.Body.Len())
	}
}

// ── 5.4 pagination ───────────────────────────────────────────────────────────

// pages walks every page of path with ?limit=n and returns the ids in order
// and the size of each page.
func pages(t *testing.T, env *testutil.Env, token, path string, n int) (ids []string, sizes []int) {
	t.Helper()
	cursor := ""
	for i := 0; i < 50; i++ {
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		url := fmt.Sprintf("%s%slimit=%d", path, sep, n)
		if cursor != "" {
			url += "&cursor=" + cursor
		}
		res := mustDo(t, env, http.MethodGet, url, token, nil, http.StatusOK)
		var page []struct{ ID string }
		res.JSON(t, &page)
		sizes = append(sizes, len(page))
		for _, p := range page {
			ids = append(ids, p.ID)
		}
		if cursor = res.Header().Get(nextCursor); cursor == "" {
			return ids, sizes
		}
	}
	t.Fatal("pagination never ended")
	return
}

func checkPaging(t *testing.T, env *testutil.Env, token, path string, total int) {
	t.Helper()
	var all []struct{ ID string }
	res := mustDo(t, env, http.MethodGet, path, token, nil, http.StatusOK)
	res.JSON(t, &all)
	if len(all) != total || res.Header().Get(nextCursor) != "" {
		t.Fatalf("%s: one page should hold all %d (got %d, cursor %q)", path, total, len(all), res.Header().Get(nextCursor))
	}
	ids, sizes := pages(t, env, token, path, 2)
	want := []int{}
	for left := total; left > 0; left -= 2 {
		want = append(want, min(left, 2))
	}
	if fmt.Sprint(sizes) != fmt.Sprint(want) {
		t.Fatalf("%s: page sizes %v, want %v", path, sizes, want)
	}
	for i := range all {
		if ids[i] != all[i].ID {
			t.Fatalf("%s: paged order %v differs from full list", path, ids)
		}
	}
}

func TestListsPaginateWithCursor(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	for i := range 5 {
		mustDo(t, env, http.MethodPost, "/api/v1/debts", u.Token, map[string]any{"kind": "lent", "person": fmt.Sprintf("P%d", i), "amount": 10}, http.StatusCreated)
	}
	// Debts take today's date on create; spread them so the (date, id) key matters.
	env.DB.Exec(`UPDATE debts SET date = CASE person WHEN 'P2' THEN DATE '2026-11-15' WHEN 'P3' THEN DATE '2026-12-03' ELSE DATE '2026-12-01' END`)
	checkPaging(t, env, u.Token, "/api/v1/debts", 5)

	for _, name := range []string{"beta", "Alpha", "gamma", "alpha", "Delta"} {
		mustDo(t, env, http.MethodPost, "/api/v1/projects", u.Token, map[string]any{"name": name}, http.StatusCreated)
	}
	checkPaging(t, env, u.Token, "/api/v1/projects", 5)

	for _, b := range []struct{ cat, month string }{{"Food", "2026-12"}, {"Bills", "2026-12"}, {"Food", "2026-11"}, {"Rent", "2026-10"}, {"Bills", "2026-11"}} {
		mustDo(t, env, http.MethodPost, "/api/v1/budgets", u.Token, map[string]any{"category": b.cat, "month": b.month, "limit": 10}, http.StatusCreated)
	}
	checkPaging(t, env, u.Token, "/api/v1/budgets", 5)

	// One month is never paginated.
	var dec []any
	if res := mustDo(t, env, http.MethodGet, "/api/v1/budgets?month=2026-12&limit=1", u.Token, nil, http.StatusOK); res.Header().Get(nextCursor) != "" {
		t.Fatal("month list returned a cursor")
	} else if res.JSON(t, &dec); len(dec) != 2 {
		t.Fatalf("month list: %d budgets, want 2", len(dec))
	}
}

func TestPaginationRejectsBadInput(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	for _, q := range []string{"limit=0", "limit=-3", "limit=ten", "cursor=nope", "cursor=WyJhIl0"} {
		mustDo(t, env, http.MethodGet, "/api/v1/debts?"+q, u.Token, nil, http.StatusBadRequest)
	}
	mustDo(t, env, http.MethodGet, "/api/v1/debts?limit=5000", u.Token, nil, http.StatusOK) // capped at 200
}

func TestProjectListReturnsTotalsNotContributions(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	var p struct{ ID string }
	mustDo(t, env, http.MethodPost, "/api/v1/projects", u.Token, map[string]any{"name": "Trip", "target": 1000}, http.StatusCreated).JSON(t, &p)
	for _, c := range []struct {
		kind   string
		amount int
	}{{"credit", 500}, {"credit", 300}, {"debit", 120}} {
		mustDo(t, env, http.MethodPost, "/api/v1/projects/"+p.ID+"/contributions", u.Token,
			map[string]any{"member": "Alice", "amount": c.amount, "kind": c.kind, "txn": "T"}, http.StatusCreated)
	}
	var list []map[string]any
	mustDo(t, env, http.MethodGet, "/api/v1/projects", u.Token, nil, http.StatusOK).JSON(t, &list)
	got := list[0]
	if _, has := got["contributions"]; has {
		t.Fatal("list still embeds contributions")
	}
	if got["totalCredit"] != 800.0 || got["totalDebit"] != 120.0 || got["total"] != 680.0 || got["contributionCount"] != 3.0 {
		t.Fatalf("totals: %v", got)
	}
	var detail struct{ Contributions []any }
	mustDo(t, env, http.MethodGet, "/api/v1/projects/"+p.ID, u.Token, nil, http.StatusOK).JSON(t, &detail)
	if len(detail.Contributions) != 3 {
		t.Fatalf("detail has %d contributions", len(detail.Contributions))
	}
}

// ── 5.5 account adjust ───────────────────────────────────────────────────────

func TestAccountAdjustIsAtomic(t *testing.T) {
	env := testutil.New(t)
	u, other := env.Register(t, "Alice"), env.Register(t, "Bob")
	var a struct {
		ID      string
		Balance int
	}
	mustDo(t, env, http.MethodPost, "/api/v1/accounts", u.Token, map[string]any{"name": "Wallet", "type": "cash", "balance": 50}, http.StatusCreated).JSON(t, &a)
	path := "/api/v1/accounts/" + a.ID + "/adjust"

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = env.Do(t, http.MethodPost, path, u.Token, map[string]any{"delta": 100}).Code
		}()
	}
	wg.Wait()
	if codes[0] != http.StatusOK || codes[1] != http.StatusOK {
		t.Fatalf("codes %v", codes)
	}
	mustDo(t, env, http.MethodGet, "/api/v1/accounts/"+a.ID, u.Token, nil, http.StatusOK).JSON(t, &a)
	if a.Balance != 250 {
		t.Fatalf("balance %d, want 250", a.Balance)
	}

	mustDo(t, env, http.MethodPost, path, u.Token, map[string]any{"delta": -251}, http.StatusBadRequest)
	mustDo(t, env, http.MethodPost, path, u.Token, map[string]any{"delta": 0}, http.StatusBadRequest)
	mustDo(t, env, http.MethodPost, path, u.Token, map[string]any{}, http.StatusBadRequest)
	mustDo(t, env, http.MethodPost, path, other.Token, map[string]any{"delta": 10}, http.StatusNotFound)
	mustDo(t, env, http.MethodPost, path, u.Token, map[string]any{"delta": -250}, http.StatusOK).JSON(t, &a)
	if a.Balance != 0 {
		t.Fatalf("balance %d, want 0", a.Balance)
	}

	// A rename doesn't write the balance back.
	mustDo(t, env, http.MethodPost, path, u.Token, map[string]any{"delta": 40}, http.StatusOK)
	mustDo(t, env, http.MethodPatch, "/api/v1/accounts/"+a.ID, u.Token, map[string]any{"name": "Pocket money"}, http.StatusOK).JSON(t, &a)
	if a.Balance != 40 {
		t.Fatalf("balance after rename %d, want 40", a.Balance)
	}
}
