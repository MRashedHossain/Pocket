package server_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/MRashedHossain/pocket/internal/notify"
	"github.com/MRashedHossain/pocket/internal/testutil"
)

const ntfURL = "/api/v1/notifications"

type ntf struct {
	ID, Kind, Title, Body, Source string
	Link                          *string
	ReadAt                        *time.Time
}

func listNtf(t *testing.T, env *testutil.Env, token string) []ntf {
	t.Helper()
	var out []ntf
	mustDo(t, env, http.MethodGet, ntfURL+"?limit=200", token, nil, http.StatusOK).JSON(t, &out)
	return out
}

func unread(t *testing.T, env *testutil.Env, token string) int {
	t.Helper()
	var out struct{ Count int }
	mustDo(t, env, http.MethodGet, ntfURL+"/unread-count", token, nil, http.StatusOK).JSON(t, &out)
	return out.Count
}

func kinds(ns []ntf) string {
	var k []string
	for _, n := range ns {
		k = append(k, n.Kind)
	}
	return strings.Join(k, ",")
}

func spend(t *testing.T, env *testutil.Env, token string, amount int) {
	t.Helper()
	mustDo(t, env, http.MethodPost, "/api/v1/expenses", token,
		map[string]any{"date": "2026-12-05", "category": "Food", "amount": amount}, http.StatusCreated)
}

func TestBudgetAlertsAreRaisedOncePerMonth(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	mustDo(t, env, http.MethodPost, "/api/v1/budgets", u.Token,
		map[string]any{"category": "Food", "month": "2026-12", "limit": 1000}, http.StatusCreated)

	spend(t, env, u.Token, 500) // 50 %
	if got := listNtf(t, env, u.Token); len(got) != 0 {
		t.Fatalf("at 50 %%: %v", kinds(got))
	}
	spend(t, env, u.Token, 450) // 95 %: raised with these numbers
	spend(t, env, u.Token, 10)  // still near: no repeat
	got := listNtf(t, env, u.Token)
	if kinds(got) != "budget_near" || !strings.Contains(got[0].Body, "৳950 of your ৳1,000 Food budget for December 2026 (95%)") {
		t.Fatalf("at 95 %%: %+v", got)
	}
	spend(t, env, u.Token, 100) // over
	spend(t, env, u.Token, 100) // still over: no repeat
	got = listNtf(t, env, u.Token)
	if kinds(got) != "budget_over,budget_near" {
		t.Fatalf("after going over: %v", kinds(got))
	}
	if got[0].Title != "Food budget is over" || got[0].Link == nil || *got[0].Link != "/budgets" || got[0].Source != "system" {
		t.Fatalf("over notification: %+v", got[0])
	}
	// Another month, or a category without a budget, raises nothing.
	mustDo(t, env, http.MethodPost, "/api/v1/expenses", u.Token,
		map[string]any{"date": "2027-01-02", "category": "Food", "amount": 5000}, http.StatusCreated)
	mustDo(t, env, http.MethodPost, "/api/v1/expenses", u.Token,
		map[string]any{"date": "2026-12-05", "category": "Bills", "amount": 5000}, http.StatusCreated)
	if n := len(listNtf(t, env, u.Token)); n != 2 {
		t.Fatalf("notifications = %d, want still 2", n)
	}
}

func TestBudgetAlertsCanBeTurnedOff(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	var s struct{ NotifyBudget, NotifyIou bool }
	mustDo(t, env, http.MethodGet, "/api/v1/settings", u.Token, nil, http.StatusOK).JSON(t, &s)
	if !s.NotifyBudget || !s.NotifyIou {
		t.Fatalf("defaults %+v, want both on", s)
	}
	mustDo(t, env, http.MethodPatch, "/api/v1/settings", u.Token, map[string]any{"notifyBudget": false}, http.StatusOK).JSON(t, &s)
	if s.NotifyBudget || !s.NotifyIou {
		t.Fatalf("after turning budget alerts off: %+v", s)
	}
	mustDo(t, env, http.MethodPost, "/api/v1/budgets", u.Token,
		map[string]any{"category": "Food", "month": "2026-12", "limit": 100}, http.StatusCreated)
	spend(t, env, u.Token, 500)
	if got := listNtf(t, env, u.Token); len(got) != 0 {
		t.Fatalf("with alerts off: %v", kinds(got))
	}
}

func send(t *testing.T, env *testutil.Env, userID, title string) {
	t.Helper()
	if _, err := notify.Send(context.Background(), env.DB, notify.Message{
		UserID: userID, Kind: "admin", Source: "admin", Title: title, Body: "Hello " + title,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestNotificationAPI(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	other := env.Register(t, "Bob")
	for i := 1; i <= 5; i++ {
		send(t, env, u.ID, fmt.Sprintf("n%d", i))
	}
	send(t, env, other.ID, "for bob")

	// Pagination: newest first, every row once.
	var seen []string
	url := ntfURL + "?limit=2"
	for page := 0; page < 5 && url != ""; page++ {
		res := mustDo(t, env, http.MethodGet, url, u.Token, nil, http.StatusOK)
		var rows []ntf
		res.JSON(t, &rows)
		for _, r := range rows {
			seen = append(seen, r.Title)
		}
		url = ""
		if c := res.Header().Get("X-Next-Cursor"); c != "" {
			url = ntfURL + "?limit=2&cursor=" + c
		}
	}
	if strings.Join(seen, ",") != "n5,n4,n3,n2,n1" {
		t.Fatalf("pages gave %v", seen)
	}
	env.Do(t, http.MethodGet, ntfURL+"?cursor=garbage", u.Token, nil)
	if got := env.Do(t, http.MethodGet, ntfURL+"?cursor=garbage", u.Token, nil).Code; got != http.StatusBadRequest {
		t.Fatalf("bad cursor: %d", got)
	}

	all := listNtf(t, env, u.Token)
	if unread(t, env, u.Token) != 5 || unread(t, env, other.Token) != 1 {
		t.Fatal("unread counts wrong")
	}
	read := ntfURL + "/" + all[0].ID + "/read"
	mustDo(t, env, http.MethodPost, read, u.Token, nil, http.StatusNoContent)
	mustDo(t, env, http.MethodPost, read, u.Token, nil, http.StatusNoContent) // idempotent
	if unread(t, env, u.Token) != 4 {
		t.Fatal("mark read didn't lower the count")
	}
	var unreadOnly []ntf
	mustDo(t, env, http.MethodGet, ntfURL+"?unread=1", u.Token, nil, http.StatusOK).JSON(t, &unreadOnly)
	if len(unreadOnly) != 4 {
		t.Fatalf("unread=1 gave %d", len(unreadOnly))
	}

	// Someone else's notification is invisible.
	mustDo(t, env, http.MethodPost, read, other.Token, nil, http.StatusNotFound)
	mustDo(t, env, http.MethodDelete, ntfURL+"/"+all[1].ID, other.Token, nil, http.StatusNotFound)
	mustDo(t, env, http.MethodPost, ntfURL+"/nope/read", u.Token, nil, http.StatusNotFound)

	mustDo(t, env, http.MethodPost, ntfURL+"/read-all", u.Token, nil, http.StatusNoContent)
	if unread(t, env, u.Token) != 0 || unread(t, env, other.Token) != 1 {
		t.Fatal("read-all must clear only the caller's")
	}
	mustDo(t, env, http.MethodDelete, ntfURL+"/"+all[1].ID, u.Token, nil, http.StatusNoContent)
	mustDo(t, env, http.MethodDelete, ntfURL+"/"+all[1].ID, u.Token, nil, http.StatusNotFound)
	if n := len(listNtf(t, env, u.Token)); n != 4 {
		t.Fatalf("after delete: %d", n)
	}
	if got := env.Do(t, http.MethodGet, ntfURL, "", nil).Code; got != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", got)
	}
}

func TestSendRejectsBadNotifications(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	bad := []notify.Message{
		{UserID: u.ID, Kind: "admin", Title: "x", Body: "y", Link: "//evil.example/phish"},
		{UserID: u.ID, Kind: "admin", Title: "x", Body: "y", Link: "https://evil.example"},
		{UserID: u.ID, Kind: "admin", Title: "x", Body: "y", Link: "javascript:alert(1)"},
		{UserID: u.ID, Kind: "admin", Title: "  ", Body: "y"},
		{UserID: u.ID, Kind: "admin", Title: strings.Repeat("t", 121), Body: "y"},
		{UserID: u.ID, Kind: "admin", Title: "x", Body: strings.Repeat("b", 1001)},
	}
	for i, m := range bad {
		if _, err := notify.Send(context.Background(), env.DB, m); !errors.Is(err, notify.ErrInvalid) {
			t.Errorf("case %d: err = %v, want ErrInvalid", i, err)
		}
	}
	if n := len(listNtf(t, env, u.Token)); n != 0 {
		t.Fatalf("%d bad notifications were stored", n)
	}
}

func addDebt(t *testing.T, env *testutil.Env, token string, body map[string]any) string {
	t.Helper()
	var d struct{ ID string }
	mustDo(t, env, http.MethodPost, "/api/v1/debts", token, body, http.StatusCreated).JSON(t, &d)
	return d.ID
}

func TestDailyJobRaisesIOURemindersOnce(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	quiet := env.Register(t, "Quiet")
	blocked := env.Register(t, "Blocked")
	today := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

	rahim := addDebt(t, env, u.Token, map[string]any{"kind": "lent", "person": "Rahim", "amount": 5000, "due": "2026-12-11"})
	mustDo(t, env, http.MethodPost, "/api/v1/debts/"+rahim+"/payments", u.Token, map[string]any{"amount": 1000}, http.StatusCreated)
	addDebt(t, env, u.Token, map[string]any{"kind": "borrowed", "person": "Karim", "amount": 2000, "due": "2026-12-01"})
	paid := addDebt(t, env, u.Token, map[string]any{"kind": "lent", "person": "Nadia", "amount": 800, "due": "2026-12-01"})
	mustDo(t, env, http.MethodPost, "/api/v1/debts/"+paid+"/payments", u.Token, map[string]any{"amount": 800}, http.StatusCreated)
	addDebt(t, env, u.Token, map[string]any{"kind": "lent", "person": "Later", "amount": 100, "due": "2026-12-20"})
	addDebt(t, env, u.Token, map[string]any{"kind": "lent", "person": "NoDue", "amount": 100})

	mustDo(t, env, http.MethodPatch, "/api/v1/settings", quiet.Token, map[string]any{"notifyIou": false}, http.StatusOK)
	addDebt(t, env, quiet.Token, map[string]any{"kind": "lent", "person": "X", "amount": 100, "due": "2026-12-11"})
	addDebt(t, env, blocked.Token, map[string]any{"kind": "lent", "person": "Y", "amount": 100, "due": "2026-12-11"})
	env.DB.Exec(`UPDATE users SET blocked_at = now() WHERE id = ?`, blocked.ID)

	created, err := notify.Daily(context.Background(), env.DB, today)
	if err != nil || created != 2 {
		t.Fatalf("first run: created %d, err %v; want 2", created, err)
	}
	got := listNtf(t, env, u.Token)
	byKind := map[string]ntf{}
	for _, n := range got {
		byKind[n.Kind] = n
	}
	due, over := byKind["iou_due"], byKind["iou_overdue"]
	if due.Title != "IOU due tomorrow: Rahim" || due.Body != "Rahim owes you ৳4,000, due tomorrow." {
		t.Fatalf("due = %+v", due)
	}
	if over.Title != "IOU overdue: Karim" || over.Body != "You still owe Karim ৳2,000. It is past its due date." {
		t.Fatalf("overdue = %+v", over)
	}
	if due.Link == nil || *due.Link != "/debts" {
		t.Fatalf("link = %v", due.Link)
	}

	if created, err := notify.Daily(context.Background(), env.DB, today); err != nil || created != 0 {
		t.Fatalf("second run: created %d, err %v; want 0", created, err)
	}
	// Next day: Rahim's IOU is now overdue, which is a new reminder.
	if created, err := notify.Daily(context.Background(), env.DB, today.AddDate(0, 0, 2)); err != nil || created != 1 {
		t.Fatalf("two days later: created %d, err %v; want 1 (Rahim overdue)", created, err)
	}
	var others int64
	env.DB.Raw(`SELECT COUNT(*) FROM notifications WHERE user_id IN (?, ?)`, quiet.ID, blocked.ID).Scan(&others)
	if others != 0 {
		t.Fatalf("opted-out or blocked users got %d notifications", others)
	}
}

func TestDailyJobDeletesOldNotifications(t *testing.T) {
	env := testutil.New(t)
	u := env.Register(t, "Alice")
	for _, title := range []string{"fresh", "old-read", "old-unread", "ancient"} {
		send(t, env, u.ID, title)
	}
	now := time.Now()
	env.DB.Exec(`UPDATE notifications SET created_at = ?, read_at = ? WHERE title = 'old-read'`, now.AddDate(0, 0, -100), now.AddDate(0, 0, -99))
	env.DB.Exec(`UPDATE notifications SET created_at = ? WHERE title = 'old-unread'`, now.AddDate(0, 0, -100))
	env.DB.Exec(`UPDATE notifications SET created_at = ? WHERE title = 'ancient'`, now.AddDate(-1, 0, -1))
	if _, err := notify.Daily(context.Background(), env.DB, now); err != nil {
		t.Fatal(err)
	}
	var left []string
	env.DB.Raw(`SELECT title FROM notifications ORDER BY title`).Scan(&left)
	if strings.Join(left, ",") != "fresh,old-unread" {
		t.Fatalf("kept %v, want fresh and old-unread", left)
	}
}
