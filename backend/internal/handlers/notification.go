package handlers

import (
	"net/http"
	"time"

	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/MRashedHossain/pocket/internal/notify"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// alertBudget raises a budget_near / budget_over notification if this saved
// expense pushed its category's budget for that month past 90 % or 100 %.
// Best effort: a failure is logged and never fails the save.
func alertBudget(c *gin.Context, db *gorm.DB, e models.Expense) {
	err := notify.CheckBudget(c.Request.Context(), db, e.UserID, e.Category, e.Date.Format("2006-01"))
	notify.Log(c.Request.Context(), "budget alert", err, "user_id", e.UserID)
}

type notificationOut struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Link      *string    `json:"link"`
	Source    string     `json:"source"`
	CreatedAt time.Time  `json:"createdAt"`
	ReadAt    *time.Time `json:"readAt"`
}

func toNotificationOut(n models.Notification) notificationOut {
	return notificationOut{ID: n.ID, Kind: n.Kind, Title: n.Title, Body: n.Body, Link: n.Link,
		Source: n.Source, CreatedAt: n.CreatedAt, ReadAt: n.ReadAt}
}

// notificationCursor: newest first, (created_at DESC, id DESC).
var notificationCursor = cursorSpec{n: 2}

// ListNotifications: GET /notifications?limit=&cursor=&unread=1
func ListNotifications(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		pg, ok := parsePage(c, notificationCursor)
		if !ok {
			return
		}
		q := db.Where("user_id = ?", currentUser(c).ID)
		if c.Query("unread") == "1" || c.Query("unread") == "true" {
			q = q.Where("read_at IS NULL")
		}
		if k := pg.after; k != nil {
			if _, err := time.Parse(time.RFC3339Nano, k[0]); err != nil {
				validationErr(c, "cursor is not valid")
				return
			}
			q = q.Where("(created_at, id) < (?::timestamptz, ?)", k[0], k[1])
		}
		var rows []models.Notification
		if dbErr(c, q.Order("created_at DESC, id DESC").Limit(pg.limit+1).Find(&rows).Error) {
			return
		}
		rows = setNextCursor(c, pg, rows, func(n models.Notification) []string {
			return []string{n.CreatedAt.Format(time.RFC3339Nano), n.ID}
		})
		out := make([]notificationOut, len(rows))
		for i, n := range rows {
			out[i] = toNotificationOut(n)
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, out)
	}
}

// UnreadNotificationCount: GET /notifications/unread-count -> {"count": n}
func UnreadNotificationCount(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var n int64
		if dbErr(c, db.Model(&models.Notification{}).
			Where("user_id = ? AND read_at IS NULL", currentUser(c).ID).Count(&n).Error) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"count": n})
	}
}

// MarkNotificationRead: POST /notifications/:id/read. Idempotent.
func MarkNotificationRead(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		res := db.Model(&models.Notification{}).
			Where("id = ? AND user_id = ? AND read_at IS NULL", c.Param("id"), currentUser(c).ID).
			UpdateColumn("read_at", time.Now())
		if dbErr(c, res.Error) {
			return
		}
		if res.RowsAffected == 0 && !ownsNotification(c, db) {
			return
		}
		c.Status(http.StatusNoContent)
	}
}

// MarkAllNotificationsRead: POST /notifications/read-all
func MarkAllNotificationsRead(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		if dbErr(c, db.Model(&models.Notification{}).
			Where("user_id = ? AND read_at IS NULL", currentUser(c).ID).
			UpdateColumn("read_at", time.Now()).Error) {
			return
		}
		c.Status(http.StatusNoContent)
	}
}

// DeleteNotification: DELETE /notifications/:id
func DeleteNotification(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		res := db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).Delete(&models.Notification{})
		if dbErr(c, res.Error) {
			return
		}
		if res.RowsAffected == 0 {
			notFound(c, "Notification")
			return
		}
		c.Status(http.StatusNoContent)
	}
}

// ownsNotification answers 404 itself (and returns false) unless the caller
// has a notification with the :id in the path.
func ownsNotification(c *gin.Context, db *gorm.DB) bool {
	var n int64
	if dbErr(c, db.Model(&models.Notification{}).
		Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).Count(&n).Error) {
		return false
	}
	if n == 0 {
		notFound(c, "Notification")
		return false
	}
	return true
}
