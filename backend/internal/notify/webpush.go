package notify

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/MRashedHossain/pocket/internal/models"
	webpush "github.com/SherClockHolmes/webpush-go"
	"gorm.io/gorm"
)

// pushTTL: how long a push service keeps a message for an offline device.
const pushTTL = 24 * 60 * 60

// WebPushConfig configures the Web Push Deliverer.
type WebPushConfig struct {
	PublicKey, PrivateKey string // VAPID key pair (base64url), see `make vapid`
	Subject               string // mailto:… or https://…
	Queue                 int    // pending pushes kept; when full, new ones are dropped (default 1000)
	Workers               int    // concurrent senders (default 4)
	Client                webpush.HTTPClient
}

// WebPush is the Deliverer that sends notifications to the user's devices.
// Deliver only queues: a bounded pool of workers does the sending, so a slow
// push service never holds up a request. The notifications table stays the
// source of truth; push is best effort.
type WebPush struct {
	db    *gorm.DB
	cfg   WebPushConfig
	queue chan models.Notification
}

// NewWebPush returns a Deliverer; call Start to begin sending.
func NewWebPush(db *gorm.DB, cfg WebPushConfig) *WebPush {
	if cfg.Queue <= 0 {
		cfg.Queue = 1000
	}
	if cfg.Workers <= 0 {
		cfg.Workers = 4
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: 15 * time.Second}
	}
	// webpush-go adds "mailto:" itself unless the subject is an https URL.
	cfg.Subject = strings.TrimPrefix(cfg.Subject, "mailto:")
	return &WebPush{db: db, cfg: cfg, queue: make(chan models.Notification, cfg.Queue)}
}

// Deliver queues n for its user's devices. It never blocks: with the queue
// full the push is dropped (the notification is still in the bell).
func (w *WebPush) Deliver(_ context.Context, n models.Notification) {
	select {
	case w.queue <- n:
	default:
		Stats.PushDropped.Add(1)
		slog.Warn("notify: push queue full, dropped", "notification_id", n.ID, "user_id", n.UserID)
	}
}

// Start runs the workers until ctx ends. Pushes still queued then are
// dropped. The channel closes when every worker has stopped.
func (w *WebPush) Start(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	var wg sync.WaitGroup
	for range w.cfg.Workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case n := <-w.queue:
					w.send(ctx, n)
				}
			}
		}()
	}
	go func() { wg.Wait(); close(done) }()
	return done
}

type pushPayload struct {
	ID    string  `json:"id"`
	Title string  `json:"title"`
	Body  string  `json:"body"`
	Link  *string `json:"link"`
}

// wantsPush: admin messages always; system alerts only with push_system on.
func (w *WebPush) wantsPush(ctx context.Context, n models.Notification) (bool, error) {
	if n.Source == models.SourceAdmin {
		return true, nil
	}
	var on []bool
	err := w.db.WithContext(ctx).Raw(`SELECT push_system FROM user_settings WHERE user_id = ?`, n.UserID).Scan(&on).Error
	return len(on) == 1 && on[0], err
}

func (w *WebPush) send(ctx context.Context, n models.Notification) {
	ok, err := w.wantsPush(ctx, n)
	if err != nil || !ok {
		Log(ctx, "push settings", err, "user_id", n.UserID)
		return
	}
	var subs []models.PushSubscription
	if err := w.db.WithContext(ctx).Where("user_id = ?", n.UserID).Find(&subs).Error; err != nil {
		Log(ctx, "push subscriptions", err, "user_id", n.UserID)
		return
	}
	if len(subs) == 0 {
		return
	}
	payload, _ := json.Marshal(pushPayload{ID: n.ID, Title: n.Title, Body: n.Body, Link: n.Link})
	for _, s := range subs {
		w.sendOne(ctx, s, payload)
	}
}

func (w *WebPush) sendOne(ctx context.Context, s models.PushSubscription, payload []byte) {
	res, err := webpush.SendNotificationWithContext(ctx, payload,
		&webpush.Subscription{Endpoint: s.Endpoint, Keys: webpush.Keys{P256dh: s.P256dh, Auth: s.Auth}},
		&webpush.Options{HTTPClient: w.cfg.Client, Subscriber: w.cfg.Subject, TTL: pushTTL,
			VAPIDPublicKey: w.cfg.PublicKey, VAPIDPrivateKey: w.cfg.PrivateKey, Urgency: webpush.UrgencyNormal})
	if err != nil {
		Stats.PushFailed.Add(1)
		slog.Warn("notify: push failed", "err", err, "subscription_id", s.ID)
		return
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		// The device unsubscribed or the subscription expired: forget it.
		Stats.PushRemoved.Add(1)
		Log(ctx, "remove push subscription", w.db.WithContext(ctx).Delete(&models.PushSubscription{}, "id = ?", s.ID).Error)
	case res.StatusCode >= 200 && res.StatusCode < 300:
		Stats.PushSent.Add(1)
		Log(ctx, "push last_used_at", w.db.WithContext(ctx).Model(&models.PushSubscription{}).
			Where("id = ?", s.ID).UpdateColumn("last_used_at", time.Now()).Error)
	default:
		Stats.PushFailed.Add(1)
		slog.Warn("notify: push rejected", "status", res.StatusCode, "subscription_id", s.ID)
	}
}

// GenerateVAPIDKeys makes a new VAPID key pair (base64url).
func GenerateVAPIDKeys() (publicKey, privateKey string, err error) {
	privateKey, publicKey, err = webpush.GenerateVAPIDKeys()
	return publicKey, privateKey, err
}
