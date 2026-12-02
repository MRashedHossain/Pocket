package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MRashedHossain/pocket/internal/config"
	"github.com/MRashedHossain/pocket/internal/notify"
	"github.com/MRashedHossain/pocket/internal/testutil"
)

// fakeMailer records mail, or fails when err is set.
type fakeMailer struct {
	mu   sync.Mutex
	err  error
	sent []struct{ To, Subject, Body string }
}

func (f *fakeMailer) Send(_ context.Context, to, subject, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, struct{ To, Subject, Body string }{to, subject, body})
	return nil
}

func TestResetLinkByEmail(t *testing.T) {
	m := &fakeMailer{}
	env := testutil.New(t, func(c *config.Config) { c.Mailer, c.PublicURL = m, "https://pocket.example.com" })
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	alice := env.Register(t, "Alice")

	var cfg struct{ Mail, Push bool }
	mustDo(t, env, http.MethodGet, "/api/v1/admin/config", root.Token, nil, http.StatusOK).JSON(t, &cfg)
	if !cfg.Mail || cfg.Push {
		t.Fatalf("config = %+v", cfg)
	}

	url := "/api/v1/admin/users/" + alice.ID + "/reset-password"
	res := mustDo(t, env, http.MethodPost, url, root.Token, map[string]string{"delivery": "email"}, http.StatusCreated)
	if strings.Contains(res.Body.String(), "reset-password/") || !strings.Contains(res.Body.String(), `"emailed":true`) {
		t.Fatalf("emailed response leaks the link or lacks emailed: %s", res.Body)
	}
	if len(m.sent) != 1 || m.sent[0].To != alice.Email || !strings.Contains(m.sent[0].Body, "https://pocket.example.com/reset-password/") {
		t.Fatalf("mail = %+v", m.sent)
	}
	body := m.sent[0].Body
	i := strings.Index(body, "/reset-password/") + len("/reset-password/")
	token := body[i : i+strings.IndexAny(body[i:], "\n ")]
	if r := useReset(t, env, token, "brand-new-pass"); r.Code != http.StatusNoContent {
		t.Fatalf("emailed link: %d %s", r.Code, r.Body)
	}
	var audit string
	env.DB.Raw(`SELECT detail::text FROM admin_audit WHERE action = 'reset_password'`).Scan(&audit)
	if !strings.Contains(audit, `"delivery": "email"`) || strings.Contains(audit, token) {
		t.Fatalf("audit = %s", audit)
	}

	// A failed send withdraws the link.
	m.err = errors.New("smtp down")
	res = mustDo(t, env, http.MethodPost, url, root.Token, map[string]string{"delivery": "email"}, http.StatusBadGateway)
	if !strings.Contains(res.Body.String(), "mail_failed") {
		t.Fatalf("failed send: %s", res.Body)
	}
	var open int
	env.DB.Raw(`SELECT COUNT(*) FROM password_resets WHERE user_id = ? AND used_at IS NULL`, alice.ID).Scan(&open)
	if open != 0 {
		t.Fatalf("%d links left open after a failed email", open)
	}
	mustDo(t, env, http.MethodPost, url, root.Token, map[string]string{"delivery": "fax"}, http.StatusBadRequest)

	// Without SMTP: copy only.
	plain := testutil.New(t)
	r2 := plain.Register(t, "Root")
	makeAdmin(t, plain, r2)
	a2 := plain.Register(t, "Alice")
	res = mustDo(t, plain, http.MethodPost, "/api/v1/admin/users/"+a2.ID+"/reset-password", r2.Token,
		map[string]string{"delivery": "email"}, http.StatusConflict)
	if !strings.Contains(res.Body.String(), "mail_disabled") {
		t.Fatalf("no SMTP: %s", res.Body)
	}
}

type auditRow struct {
	ID, Action, TargetName string
	AdminName              *string
	Detail                 map[string]any
}

func TestAuditLogPage(t *testing.T) {
	useFakeDeliverer(t)
	env := testutil.New(t)
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	boss := env.Register(t, "Boss")
	makeAdmin(t, env, boss)
	alice := env.Register(t, "Alice")
	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/"+alice.ID+"/block", root.Token, map[string]string{"reason": "spam"}, http.StatusOK)
	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/"+alice.ID+"/unblock", boss.Token, nil, http.StatusOK)
	mustDo(t, env, http.MethodPost, msgURL(alice.ID), root.Token, map[string]string{"title": "Hi", "body": "Hello"}, http.StatusCreated)

	var all []auditRow
	mustDo(t, env, http.MethodGet, "/api/v1/admin/audit?limit=200", root.Token, nil, http.StatusOK).JSON(t, &all)
	// 2 grant_admin (system) + block + unblock + notify, newest first.
	if len(all) != 5 || all[0].Action != "notify" || all[0].TargetName != "Alice" || all[0].Detail["title"] != "Hi" {
		t.Fatalf("audit = %+v", all)
	}
	var byAction []auditRow
	mustDo(t, env, http.MethodGet, "/api/v1/admin/audit?action=block", root.Token, nil, http.StatusOK).JSON(t, &byAction)
	if len(byAction) != 1 || byAction[0].AdminName == nil || *byAction[0].AdminName != "Root" || byAction[0].Detail["reason"] != "spam" {
		t.Fatalf("action=block: %+v", byAction)
	}
	var byAdmin []auditRow
	mustDo(t, env, http.MethodGet, "/api/v1/admin/audit?adminId="+boss.ID, root.Token, nil, http.StatusOK).JSON(t, &byAdmin)
	if len(byAdmin) != 1 || byAdmin[0].Action != "unblock" {
		t.Fatalf("adminId=boss: %+v", byAdmin)
	}
	mustDo(t, env, http.MethodGet, "/api/v1/admin/audit?action=drop", root.Token, nil, http.StatusBadRequest)
	ids, _ := pages(t, env, root.Token, "/api/v1/admin/audit", 2)
	if len(ids) != 5 {
		t.Fatalf("paged %d rows, want 5", len(ids))
	}

	var admins []struct{ Name string }
	mustDo(t, env, http.MethodGet, "/api/v1/admin/admins", root.Token, nil, http.StatusOK).JSON(t, &admins)
	if len(admins) != 2 || admins[0].Name != "Boss" || admins[1].Name != "Root" {
		t.Fatalf("admins = %+v", admins)
	}
	carl := env.Register(t, "Carl") // alice's token ended when she was blocked
	if got := env.Do(t, http.MethodGet, "/api/v1/admin/audit", carl.Token, nil).Code; got != http.StatusNotFound {
		t.Fatalf("non-admin audit: %d", got)
	}
}

type announcement struct {
	ID, Status  string
	Total, Sent int
}

func TestAnnouncementReachesActiveUsersOnce(t *testing.T) {
	fake := useFakeDeliverer(t)
	oldBatch, oldPause := notify.AnnounceBatch, notify.AnnouncePause
	notify.AnnounceBatch, notify.AnnouncePause = 2, time.Millisecond
	t.Cleanup(func() { notify.WaitJobs(); notify.AnnounceBatch, notify.AnnouncePause = oldBatch, oldPause })

	env := testutil.New(t)
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	var active []testutil.User
	for _, n := range []string{"A", "B", "C", "D"} {
		u := env.Register(t, n)
		seen(t, env, u.ID, ago(time.Hour))
		active = append(active, u)
	}
	gone := env.Register(t, "Gone")
	seen(t, env, gone.ID, ago(90*24*time.Hour))
	blocked := env.Register(t, "Blocked")
	seen(t, env, blocked.ID, ago(time.Hour))
	block(t, env, blocked.ID)
	mustDo(t, env, http.MethodGet, "/api/v1/admin/stats", root.Token, nil, http.StatusOK) // root is active too

	mustDo(t, env, http.MethodPost, "/api/v1/admin/announcements", root.Token,
		map[string]string{"title": "", "body": "x"}, http.StatusBadRequest)
	var a announcement
	mustDo(t, env, http.MethodPost, "/api/v1/admin/announcements", root.Token,
		map[string]string{"title": "New feature", "body": "Budgets can now be imported.", "link": "/budgets"}, http.StatusAccepted).JSON(t, &a)
	if a.Total != 5 {
		t.Fatalf("announcement total = %d, want 5 (4 users + root)", a.Total)
	}
	notify.WaitJobs()

	var list []announcement
	mustDo(t, env, http.MethodGet, "/api/v1/admin/announcements", root.Token, nil, http.StatusOK).JSON(t, &list)
	if len(list) != 1 || list[0].Status != "done" || list[0].Sent != 5 {
		t.Fatalf("announcements = %+v", list)
	}
	for _, u := range active {
		if got := listNtf(t, env, u.Token); len(got) != 1 || got[0].Title != "New feature" || got[0].Source != "admin" {
			t.Fatalf("%s's bell = %+v", u.Name, got)
		}
	}
	// Checked in the database: calling the API as them would make them active.
	var others int
	env.DB.Raw(`SELECT COUNT(*) FROM notifications WHERE user_id IN (?, ?)`, gone.ID, blocked.ID).Scan(&others)
	if others != 0 {
		t.Fatalf("inactive or blocked users got %d notifications", others)
	}
	if n := len(fake.all()); n != 5 {
		t.Fatalf("delivered %d, want 5", n)
	}

	// Running it again (a resume after a crash) adds nothing.
	env.DB.Exec(`UPDATE announcements SET status = 'sending' WHERE id = ?`, a.ID)
	notify.RunAnnouncement(context.Background(), env.DB, a.ID, 30)
	var copies int
	env.DB.Raw(`SELECT COUNT(*) FROM notifications WHERE dedupe_key = ?`, "announce:"+a.ID).Scan(&copies)
	if copies != 5 {
		t.Fatalf("%d copies after a re-run, want 5", copies)
	}

	// One at a time.
	env.DB.Exec(`UPDATE announcements SET status = 'sending' WHERE id = ?`, a.ID)
	mustDo(t, env, http.MethodPost, "/api/v1/admin/announcements", root.Token,
		map[string]string{"title": "Again", "body": "x"}, http.StatusConflict)

	var audit int
	env.DB.Raw(`SELECT COUNT(*) FROM admin_audit WHERE action = 'announce' AND admin_id = ?`, root.ID).Scan(&audit)
	if audit != 1 {
		t.Fatalf("announce audit rows = %d", audit)
	}
}

// forbiddenKeys finds JSON object keys that would carry a user's financial
// data (decision D6).
func forbiddenKeys(v any, path string, found *[]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			switch strings.ToLower(k) {
			case "amount", "note", "notes", "category", "limit", "balance", "spent", "paidamount", "remaining":
				*found = append(*found, path+"."+k)
			}
			forbiddenKeys(val, path+"."+k, found)
		}
	case []any:
		for _, val := range x {
			forbiddenKeys(val, path+"[]", found)
		}
	}
}

func TestAdminJSONNeverCarriesFinancialData(t *testing.T) {
	useFakeDeliverer(t)
	t.Cleanup(notify.WaitJobs)
	env := testutil.New(t)
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	alice := env.Register(t, "Alice")
	mustDo(t, env, http.MethodPost, "/api/v1/expenses", alice.Token,
		map[string]any{"amount": 900, "category": "Food", "date": "2026-12-01", "note": "secret dinner"}, http.StatusCreated)
	mustDo(t, env, http.MethodPost, "/api/v1/budgets", alice.Token,
		map[string]any{"category": "Food", "month": "2026-12", "limit": 1000}, http.StatusCreated)
	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/"+alice.ID+"/block", root.Token, map[string]string{"reason": "test"}, http.StatusOK)
	mustDo(t, env, http.MethodPost, "/api/v1/admin/users/"+alice.ID+"/unblock", root.Token, nil, http.StatusOK)
	mustDo(t, env, http.MethodPost, msgURL(alice.ID), root.Token, map[string]string{"title": "Hi", "body": "Hello"}, http.StatusCreated)
	mustDo(t, env, http.MethodPost, "/api/v1/admin/announcements", root.Token, map[string]string{"title": "Hi all", "body": "Hello"}, http.StatusAccepted)
	notify.WaitJobs()

	for _, path := range []string{
		"/admin/stats", "/admin/config", "/admin/admins", "/admin/users?status=all", "/admin/users/" + alice.ID,
		"/admin/audit", "/admin/announcements",
	} {
		res := mustDo(t, env, http.MethodGet, "/api/v1"+path, root.Token, nil, http.StatusOK)
		var v any
		if err := json.Unmarshal(res.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		var found []string
		forbiddenKeys(v, path, &found)
		if len(found) > 0 || strings.Contains(res.Body.String(), "secret dinner") {
			t.Errorf("%s exposes %v: %s", path, found, res.Body)
		}
	}
	for _, path := range []string{"/admin/users/" + alice.ID + "/block", "/admin/users/" + alice.ID + "/unblock"} {
		res := mustDo(t, env, http.MethodPost, "/api/v1"+path, root.Token, map[string]string{"reason": "x"}, http.StatusOK)
		var v any
		json.Unmarshal(res.Body.Bytes(), &v)
		var found []string
		forbiddenKeys(v, path, &found)
		if len(found) > 0 {
			t.Errorf("%s exposes %v", path, found)
		}
	}
}
