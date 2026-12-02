package server_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MRashedHossain/pocket/internal/config"
	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/MRashedHossain/pocket/internal/notify"
	"github.com/MRashedHossain/pocket/internal/testutil"
)

// fakeDeliverer records what would have been pushed.
type fakeDeliverer struct {
	mu  sync.Mutex
	got []models.Notification
}

func (f *fakeDeliverer) Deliver(_ context.Context, n models.Notification) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, n)
}

func (f *fakeDeliverer) all() []models.Notification {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]models.Notification(nil), f.got...)
}

func useFakeDeliverer(t *testing.T) *fakeDeliverer {
	f := &fakeDeliverer{}
	old := notify.SetDeliverer(f)
	t.Cleanup(func() { notify.SetDeliverer(old) })
	return f
}

func msgURL(id string) string { return "/api/v1/admin/users/" + id + "/notifications" }

func TestAdminSendsAMessage(t *testing.T) {
	fake := useFakeDeliverer(t)
	env := testutil.New(t)
	root := env.Register(t, "Root")
	makeAdmin(t, env, root)
	alice := env.Register(t, "Alice")
	bob := env.Register(t, "Bob")

	msg := map[string]string{"title": " Scheduled maintenance ", "body": "Offline for 10 minutes tonight.", "link": "/settings"}
	var out ntf
	mustDo(t, env, http.MethodPost, msgURL(alice.ID), root.Token, msg, http.StatusCreated).JSON(t, &out)
	if out.Title != "Scheduled maintenance" || out.Source != "admin" || out.Kind != "admin" {
		t.Fatalf("response = %+v", out)
	}
	got := listNtf(t, env, alice.Token)
	if len(got) != 1 || got[0].Title != "Scheduled maintenance" || got[0].Link == nil || *got[0].Link != "/settings" {
		t.Fatalf("alice's bell = %+v", got)
	}
	if n := len(listNtf(t, env, bob.Token)); n != 0 {
		t.Fatalf("bob got %d notifications", n)
	}
	d := fake.all()
	if len(d) != 1 || d[0].UserID != alice.ID || d[0].Kind != "admin" || d[0].Source != "admin" ||
		d[0].SenderID == nil || *d[0].SenderID != root.ID || d[0].Body != "Offline for 10 minutes tonight." {
		t.Fatalf("delivered = %+v", d)
	}
	var audit string
	env.DB.Raw(`SELECT detail::text FROM admin_audit WHERE action = 'notify' AND target_user_id = ?`, alice.ID).Scan(&audit)
	if !strings.Contains(audit, "Scheduled maintenance") {
		t.Fatalf("audit detail = %q", audit)
	}

	for _, bad := range []map[string]string{
		{"title": "", "body": "x"},
		{"title": strings.Repeat("t", 121), "body": "x"},
		{"title": "x", "body": strings.Repeat("b", 1001)},
		{"title": "x", "body": "x", "link": "https://evil.example"},
		{"title": "x", "body": "x", "link": "//evil.example"},
	} {
		mustDo(t, env, http.MethodPost, msgURL(alice.ID), root.Token, bad, http.StatusBadRequest)
	}
	if got := env.Do(t, http.MethodPost, msgURL(alice.ID), bob.Token, msg).Code; got != http.StatusNotFound {
		t.Fatalf("non-admin: %d, want 404", got)
	}
	mustDo(t, env, http.MethodPost, msgURL("nope"), root.Token, msg, http.StatusNotFound)
	block(t, env, bob.ID)
	mustDo(t, env, http.MethodPost, msgURL(bob.ID), root.Token, msg, http.StatusConflict)
	if len(fake.all()) != 1 {
		t.Fatal("a failed send was delivered")
	}
}

func TestAdminMessagesAreRateLimited(t *testing.T) {
	useFakeDeliverer(t)
	msg := map[string]string{"title": "Hi", "body": "Hello"}

	perMin := testutil.New(t, func(c *config.Config) { c.AdminNotifyPerMin = 2 })
	root := perMin.Register(t, "Root")
	makeAdmin(t, perMin, root)
	alice := perMin.Register(t, "Alice")
	for range 2 {
		mustDo(t, perMin, http.MethodPost, msgURL(alice.ID), root.Token, msg, http.StatusCreated)
	}
	res := mustDo(t, perMin, http.MethodPost, msgURL(alice.ID), root.Token, msg, http.StatusTooManyRequests)
	if res.Header().Get("Retry-After") == "" {
		t.Fatal("429 without Retry-After")
	}

	perDay := testutil.New(t, func(c *config.Config) { c.AdminNotifyPerDay = 3 })
	root = perDay.Register(t, "Root")
	makeAdmin(t, perDay, root)
	alice = perDay.Register(t, "Alice")
	for range 3 {
		mustDo(t, perDay, http.MethodPost, msgURL(alice.ID), root.Token, msg, http.StatusCreated)
	}
	mustDo(t, perDay, http.MethodPost, msgURL(alice.ID), root.Token, msg, http.StatusTooManyRequests)
	// Older than a day doesn't count.
	perDay.DB.Exec(`UPDATE admin_audit SET created_at = now() - interval '25 hours' WHERE action = 'notify'`)
	mustDo(t, perDay, http.MethodPost, msgURL(alice.ID), root.Token, msg, http.StatusCreated)
}

// deviceKeys returns the keys a browser would send when subscribing.
func deviceKeys(t *testing.T) (p256dh, auth string) {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a := make([]byte, 16)
	rand.Read(a)
	return base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(a)
}

func subscribe(t *testing.T, env *testutil.Env, token, endpoint string, want int) {
	t.Helper()
	p, a := deviceKeys(t)
	mustDo(t, env, http.MethodPost, "/api/v1/push/subscriptions", token,
		map[string]any{"endpoint": endpoint, "keys": map[string]string{"p256dh": p, "auth": a}}, want)
}

func subCount(env *testutil.Env, where string, args ...any) int {
	var n int
	env.DB.Raw(`SELECT COUNT(*) FROM push_subscriptions WHERE `+where, args...).Scan(&n)
	return n
}

func TestPushSubscriptionAPI(t *testing.T) {
	off := testutil.New(t)
	u := off.Register(t, "Alice")
	var key struct {
		Enabled bool
		Key     string
	}
	mustDo(t, off, http.MethodGet, "/api/v1/push/public-key", u.Token, nil, http.StatusOK).JSON(t, &key)
	if key.Enabled || key.Key != "" {
		t.Fatalf("push off: %+v", key)
	}
	subscribe(t, off, u.Token, "https://push.example/a", http.StatusConflict)

	pub, priv, _ := notify.GenerateVAPIDKeys()
	env := testutil.New(t, func(c *config.Config) {
		c.VAPIDPublicKey, c.VAPIDPrivateKey, c.VAPIDSubject = pub, priv, "mailto:ops@example.com"
	})
	alice := env.Register(t, "Alice")
	bob := env.Register(t, "Bob")
	mustDo(t, env, http.MethodGet, "/api/v1/push/public-key", alice.Token, nil, http.StatusOK).JSON(t, &key)
	if !key.Enabled || key.Key != pub {
		t.Fatalf("push on: %+v", key)
	}
	subscribe(t, env, alice.Token, "http://push.example/insecure", http.StatusBadRequest)
	mustDo(t, env, http.MethodPost, "/api/v1/push/subscriptions", alice.Token,
		map[string]any{"endpoint": "https://push.example/a"}, http.StatusBadRequest)

	subscribe(t, env, alice.Token, "https://push.example/a", http.StatusNoContent)
	subscribe(t, env, alice.Token, "https://push.example/a", http.StatusNoContent) // upsert
	subscribe(t, env, alice.Token, "https://push.example/b", http.StatusNoContent)
	if n := subCount(env, "user_id = ?", alice.ID); n != 2 {
		t.Fatalf("alice has %d subscriptions, want 2", n)
	}
	// Bob signs in on the same browser: the device moves to him.
	subscribe(t, env, bob.Token, "https://push.example/b", http.StatusNoContent)
	if subCount(env, "user_id = ?", alice.ID) != 1 || subCount(env, "user_id = ?", bob.ID) != 1 {
		t.Fatal("re-subscribing did not move the device")
	}
	// Someone else can't remove alice's device.
	mustDo(t, env, http.MethodDelete, "/api/v1/push/subscriptions", bob.Token, map[string]string{"endpoint": "https://push.example/a"}, http.StatusNoContent)
	if subCount(env, "endpoint = ?", "https://push.example/a") != 1 {
		t.Fatal("bob removed alice's subscription")
	}
	mustDo(t, env, http.MethodDelete, "/api/v1/push/subscriptions", alice.Token, map[string]string{"endpoint": "https://push.example/a"}, http.StatusNoContent)
	if subCount(env, "user_id = ?", alice.ID) != 0 {
		t.Fatal("delete kept the subscription")
	}
	// Logout with this device's endpoint forgets it.
	mustDo(t, env, http.MethodPost, "/api/v1/auth/logout", bob.Token, map[string]string{"endpoint": "https://push.example/b"}, http.StatusNoContent)
	if subCount(env, "user_id = ?", bob.ID) != 0 {
		t.Fatal("logout kept the device's subscription")
	}
	// Logout without a body still works.
	mustDo(t, env, http.MethodPost, "/api/v1/auth/logout", alice.Token, nil, http.StatusNoContent)
}

// pushServer is a fake push service: /ok accepts, /gone answers 410.
type pushServer struct {
	*httptest.Server
	mu   sync.Mutex
	hits []*http.Request
}

func newPushServer(t *testing.T) *pushServer {
	ps := &pushServer{}
	ps.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ps.mu.Lock()
		ps.hits = append(ps.hits, r)
		ps.mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/gone") {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(ps.Close)
	return ps
}

func (ps *pushServer) requests() []*http.Request {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	return append([]*http.Request(nil), ps.hits...)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestWebPushDeliversAndForgetsGoneDevices(t *testing.T) {
	pub, priv, _ := notify.GenerateVAPIDKeys()
	env := testutil.New(t, func(c *config.Config) {
		c.VAPIDPublicKey, c.VAPIDPrivateKey, c.VAPIDSubject = pub, priv, "mailto:ops@example.com"
	})
	alice := env.Register(t, "Alice")
	ps := newPushServer(t)
	subscribe(t, env, alice.Token, ps.URL+"/ok", http.StatusNoContent)
	subscribe(t, env, alice.Token, ps.URL+"/gone", http.StatusNoContent)

	wp := notify.NewWebPush(env.DB, notify.WebPushConfig{PublicKey: pub, PrivateKey: priv,
		Subject: "mailto:ops@example.com", Workers: 2, Client: ps.Client()})
	ctx, cancel := context.WithCancel(context.Background())
	done := wp.Start(ctx)
	t.Cleanup(func() { cancel(); <-done })
	old := notify.SetDeliverer(wp)
	t.Cleanup(func() { notify.SetDeliverer(old) })

	// A system alert with push_system off (the default) is not pushed.
	send := func(source string) {
		if _, err := notify.Send(context.Background(), env.DB, notify.Message{UserID: alice.ID,
			Kind: map[string]string{"admin": "admin", "system": "budget_over"}[source], Source: source,
			Title: "T " + source, Body: "B"}); err != nil {
			t.Fatal(err)
		}
	}
	send("system")
	time.Sleep(200 * time.Millisecond)
	if n := len(ps.requests()); n != 0 {
		t.Fatalf("system alert pushed %d times with push_system off", n)
	}

	removedBefore := notify.Stats.PushRemoved.Load()
	send("admin")
	eventually(t, "both devices to be tried", func() bool { return len(ps.requests()) == 2 })
	for _, r := range ps.requests() {
		if r.Header.Get("TTL") != "86400" || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") ||
			r.Header.Get("Content-Encoding") != "aes128gcm" {
			t.Fatalf("push request headers = %v", r.Header)
		}
	}
	eventually(t, "the gone device to be forgotten", func() bool {
		return subCount(env, "endpoint = ?", ps.URL+"/gone") == 0
	})
	eventually(t, "last_used_at on the working device", func() bool {
		return subCount(env, "endpoint = ? AND last_used_at IS NOT NULL", ps.URL+"/ok") == 1
	})
	if notify.Stats.PushRemoved.Load() <= removedBefore {
		t.Fatal("removed counter did not move")
	}

	// With push_system on, system alerts are pushed too.
	mustDo(t, env, http.MethodPatch, "/api/v1/settings", alice.Token, map[string]bool{"pushSystem": true}, http.StatusOK)
	send("system")
	eventually(t, "the system alert to be pushed", func() bool { return len(ps.requests()) == 3 })
}

func TestFullPushQueueDoesNotBlock(t *testing.T) {
	env := testutil.New(t)
	// Not started: nothing drains the queue of one.
	wp := notify.NewWebPush(env.DB, notify.WebPushConfig{Queue: 1})
	before := notify.Stats.PushDropped.Load()
	start := time.Now()
	for range 3 {
		wp.Deliver(context.Background(), models.Notification{ID: "n", UserID: "u", Source: "admin"})
	}
	if time.Since(start) > 100*time.Millisecond {
		t.Fatal("Deliver blocked on a full queue")
	}
	if got := notify.Stats.PushDropped.Load() - before; got != 2 {
		t.Fatalf("dropped %d, want 2", got)
	}
}
