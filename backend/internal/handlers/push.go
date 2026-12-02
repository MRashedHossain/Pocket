package handlers

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MRashedHossain/pocket/internal/middleware"
	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/MRashedHossain/pocket/internal/notify"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ── Admin → user message (Phase 5.1) ─────────────────────────────────────────

func tooManyRequests(c *gin.Context, wait time.Duration, msg string) {
	c.Header("Retry-After", fmt.Sprint(int(math.Ceil(wait.Seconds()))))
	errResp(c, http.StatusTooManyRequests, "rate_limited", msg)
}

// SendUserNotification: POST /admin/users/:id/notifications {title, body, link?}.
// Stores an admin message for one user (it shows in their bell and is pushed
// to their devices), with an audit row, in one transaction. Each admin may
// send perMin a minute (in memory) and perDay a day (counted from the audit
// log, so it holds across restarts and servers). A blocked user gets 409.
func SendUserNotification(db *gorm.DB, perMin *middleware.Limiter, perDay int) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Title string `json:"title" binding:"required"`
			Body  string `json:"body" binding:"required"`
			Link  string `json:"link"`
		}
		if !bindJSON(c, &body) {
			return
		}
		admin := currentUser(c)
		id := c.Param("id")
		msg := notify.Message{UserID: id, Kind: models.KindAdmin, Source: models.SourceAdmin, SenderID: admin.ID,
			Title: body.Title, Body: body.Body, Link: body.Link}
		if err := notify.Validate(msg); err != nil {
			validationErr(c, strings.TrimPrefix(err.Error(), notify.ErrInvalid.Error()+": "))
			return
		}
		if ok, wait := perMin.Allow("notify:" + admin.ID); !ok {
			tooManyRequests(c, wait, "You are sending messages too fast. Wait a moment.")
			return
		}
		if perDay > 0 {
			var sent int64
			if dbErr(c, db.Model(&models.AdminAudit{}).
				Where("admin_id = ? AND action = 'notify' AND created_at > ?", admin.ID, time.Now().Add(-24*time.Hour)).
				Count(&sent).Error) {
				return
			}
			if sent >= int64(perDay) {
				tooManyRequests(c, time.Hour, fmt.Sprintf("You have sent %d messages in the last 24 hours, the most allowed.", perDay))
				return
			}
		}
		var n models.Notification
		var conflict string
		err := db.Transaction(func(tx *gorm.DB) error {
			target, err := lockTarget(tx, id)
			if err != nil {
				return err
			}
			if target.IsBlocked() {
				conflict = "This account is blocked, so it can't read messages. Unblock it first."
				return errAdminConflict
			}
			if n, _, err = notify.Store(c.Request.Context(), tx, msg); err != nil {
				return err
			}
			return writeAudit(tx, admin.ID, "notify", id, map[string]string{"title": n.Title, "notificationId": n.ID})
		})
		if !adminTxErr(c, err, conflict) {
			return
		}
		notify.Deliver(c.Request.Context(), n)
		c.JSON(http.StatusCreated, toNotificationOut(n))
	}
}

// ── Web Push subscriptions (Phase 5.2) ───────────────────────────────────────

// PushPublicKey: GET /push/public-key -> {enabled, key}. The key is the
// VAPID public key the browser subscribes with; enabled is false when the
// server has no keys (in-app notifications still work).
func PushPublicKey(key string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"enabled": key != "", "key": key})
	}
}

type pushSubBody struct {
	Endpoint string `json:"endpoint" binding:"required"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// validEndpoint: push services are always https.
func validEndpoint(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && utf8.RuneCountInString(s) <= 2000
}

// SavePushSubscription: POST /push/subscriptions {endpoint, keys:{p256dh, auth}}.
// Upserts by endpoint, so subscribing again (or as another user on a shared
// device) moves the subscription instead of duplicating it.
func SavePushSubscription(db *gorm.DB, enabled bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !enabled {
			errResp(c, http.StatusConflict, "push_disabled", "Push notifications are not set up on this server.")
			return
		}
		var body pushSubBody
		if !bindJSON(c, &body) {
			return
		}
		switch {
		case !validEndpoint(body.Endpoint):
			validationErr(c, "endpoint must be an https URL")
			return
		case body.Keys.P256dh == "" || len(body.Keys.P256dh) > 200 || body.Keys.Auth == "" || len(body.Keys.Auth) > 100:
			validationErr(c, "keys.p256dh and keys.auth are required")
			return
		}
		ua := c.Request.UserAgent()
		if len(ua) > 300 {
			ua = ua[:300]
		}
		sub := models.PushSubscription{UserID: currentUser(c).ID, Endpoint: body.Endpoint,
			P256dh: body.Keys.P256dh, Auth: body.Keys.Auth, UserAgent: ua}
		err := db.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "endpoint"}},
			DoUpdates: clause.AssignmentColumns([]string{"user_id", "p256dh", "auth", "user_agent"}),
		}).Create(&sub).Error
		if dbErr(c, err) {
			return
		}
		c.Status(http.StatusNoContent)
	}
}

// DeletePushSubscription: DELETE /push/subscriptions {endpoint}. Idempotent.
func DeletePushSubscription(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Endpoint string `json:"endpoint" binding:"required"`
		}
		if !bindJSON(c, &body) {
			return
		}
		if dbErr(c, forgetDevice(db, currentUser(c).ID, body.Endpoint)) {
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func forgetDevice(db *gorm.DB, userID, endpoint string) error {
	if endpoint == "" {
		return nil
	}
	err := db.Where("user_id = ? AND endpoint = ?", userID, endpoint).Delete(&models.PushSubscription{}).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	return err
}
