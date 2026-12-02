package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/MRashedHossain/pocket/internal/middleware"
	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/MRashedHossain/pocket/internal/notify"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AdminConfig: GET /admin/config -> which optional features this server has,
// so the dashboard shows only what works.
func AdminConfig(mailOn, pushOn bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"mail": mailOn, "push": pushOn})
	}
}

// ListAdmins: GET /admin/admins -> [{id, name, email}], for the audit filter.
func ListAdmins(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		out := []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Email string `json:"email"`
		}{}
		if dbErr(c, db.Model(&models.User{}).Select("id", "name", "email").
			Where("role = ?", models.RoleAdmin).Order("name, id").Scan(&out).Error) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, out)
	}
}

var auditActions = map[string]bool{"block": true, "unblock": true, "reset_password": true,
	"notify": true, "grant_admin": true, "announce": true}

type auditRowOut struct {
	ID          string          `json:"id"`
	Action      string          `json:"action"`
	AdminID     *string         `json:"adminId"`
	AdminName   *string         `json:"adminName"`
	TargetID    *string         `json:"targetId"`
	TargetName  *string         `json:"targetName"`
	TargetEmail *string         `json:"targetEmail"`
	Detail      json.RawMessage `json:"detail"`
	CreatedAt   time.Time       `json:"createdAt"`
}

// auditCursor: newest first, (created_at DESC, id DESC).
var auditCursor = cursorSpec{n: 2}

// ListAudit: GET /admin/audit?adminId=&action=&limit=&cursor= — every admin
// action, newest first, cursor-paginated.
func ListAudit(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		pg, ok := parsePage(c, auditCursor)
		if !ok {
			return
		}
		q := db.Table("admin_audit a").Select(`a.id, a.action, a.admin_id, adm.name AS admin_name,
				a.target_user_id AS target_id, t.name AS target_name, t.email AS target_email,
				a.detail::text AS detail, a.created_at`).
			Joins("LEFT JOIN users adm ON adm.id = a.admin_id").
			Joins("LEFT JOIN users t ON t.id = a.target_user_id")
		if v := c.Query("adminId"); v != "" {
			q = q.Where("a.admin_id = ?", v)
		}
		if v := c.Query("action"); v != "" {
			if !auditActions[v] {
				validationErr(c, "action must be one of: block unblock reset_password notify grant_admin announce")
				return
			}
			q = q.Where("a.action = ?", v)
		}
		if k := pg.after; k != nil {
			if _, err := time.Parse(time.RFC3339Nano, k[0]); err != nil {
				validationErr(c, "cursor is not valid")
				return
			}
			q = q.Where("(a.created_at, a.id) < (?::timestamptz, ?)", k[0], k[1])
		}
		var rows []struct {
			ID, Action                        string
			AdminID, AdminName                *string
			TargetID, TargetName, TargetEmail *string
			Detail                            string
			CreatedAt                         time.Time
		}
		if dbErr(c, q.Order("a.created_at DESC, a.id DESC").Limit(pg.limit+1).Scan(&rows).Error) {
			return
		}
		out := make([]auditRowOut, len(rows))
		for i, r := range rows {
			out[i] = auditRowOut{ID: r.ID, Action: r.Action, AdminID: r.AdminID, AdminName: r.AdminName,
				TargetID: r.TargetID, TargetName: r.TargetName, TargetEmail: r.TargetEmail,
				Detail: json.RawMessage(r.Detail), CreatedAt: r.CreatedAt}
		}
		out = setNextCursor(c, pg, out, func(r auditRowOut) []string {
			return []string{r.CreatedAt.Format(time.RFC3339Nano), r.ID}
		})
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, out)
	}
}

// ── Announcements ────────────────────────────────────────────────────────────

type announcementOut struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	Link       *string    `json:"link"`
	Status     string     `json:"status"` // queued, sending, done, failed
	Total      int        `json:"total"`
	Sent       int        `json:"sent"`
	AdminName  *string    `json:"adminName"`
	CreatedAt  time.Time  `json:"createdAt"`
	FinishedAt *time.Time `json:"finishedAt"`
}

// CreateAnnouncement: POST /admin/announcements {title, body, link?}. Queues
// one admin message to every active user and returns 202 at once; a
// background job sends it in batches (GET /admin/announcements shows
// progress). One announcement at a time; it counts against the admin's
// message rate limit.
func CreateAnnouncement(db *gorm.DB, perMin *middleware.Limiter, activeDays int) gin.HandlerFunc {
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
		msg := notify.Message{UserID: "all", Title: body.Title, Body: body.Body, Link: body.Link}
		if err := notify.Validate(msg); err != nil {
			validationErr(c, strings.TrimPrefix(err.Error(), notify.ErrInvalid.Error()+": "))
			return
		}
		if ok, wait := perMin.Allow("notify:" + admin.ID); !ok {
			tooManyRequests(c, wait, "You are sending messages too fast. Wait a moment.")
			return
		}
		total, err := notify.CountActiveUsers(db, activeDays)
		if dbErr(c, err) {
			return
		}
		a := models.Announcement{AdminID: &admin.ID, Title: strings.TrimSpace(body.Title), Body: strings.TrimSpace(body.Body),
			Status: "queued", Total: int(total)}
		if l := strings.TrimSpace(body.Link); l != "" {
			a.Link = &l
		}
		busy := false
		err = db.Transaction(func(tx *gorm.DB) error {
			// Serialise creators so two can't both see "none running".
			if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('pocket:announce'))`).Error; err != nil {
				return err
			}
			var running int64
			if err := tx.Model(&models.Announcement{}).Where("status IN ('queued', 'sending')").Count(&running).Error; err != nil {
				return err
			}
			if running > 0 {
				busy = true
				return errAdminConflict
			}
			if err := tx.Create(&a).Error; err != nil {
				return err
			}
			raw, _ := json.Marshal(map[string]any{"title": a.Title, "announcementId": a.ID, "users": total})
			return tx.Create(&models.AdminAudit{AdminID: &admin.ID, Action: "announce", Detail: string(raw)}).Error
		})
		if busy {
			errResp(c, http.StatusConflict, "conflict", "An announcement is still being sent. Wait for it to finish.")
			return
		}
		if dbErr(c, err) {
			return
		}
		id := a.ID
		notify.Go(func(ctx context.Context) { notify.RunAnnouncement(ctx, db, id, activeDays) })
		c.JSON(http.StatusAccepted, announcementOut{ID: a.ID, Title: a.Title, Body: a.Body, Link: a.Link,
			Status: a.Status, Total: a.Total, CreatedAt: a.CreatedAt, AdminName: &admin.Name})
	}
}

var announcementCursor = cursorSpec{n: 2}

// ListAnnouncements: GET /admin/announcements?limit=&cursor= — newest first,
// with progress.
func ListAnnouncements(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		pg, ok := parsePage(c, announcementCursor)
		if !ok {
			return
		}
		q := db.Table("announcements an").Select(`an.id, an.title, an.body, an.link, an.status, an.total, an.sent,
				adm.name AS admin_name, an.created_at, an.finished_at`).
			Joins("LEFT JOIN users adm ON adm.id = an.admin_id")
		if k := pg.after; k != nil {
			if _, err := time.Parse(time.RFC3339Nano, k[0]); err != nil {
				validationErr(c, "cursor is not valid")
				return
			}
			q = q.Where("(an.created_at, an.id) < (?::timestamptz, ?)", k[0], k[1])
		}
		out := []announcementOut{}
		if dbErr(c, q.Order("an.created_at DESC, an.id DESC").Limit(pg.limit+1).Scan(&out).Error) {
			return
		}
		out = setNextCursor(c, pg, out, func(a announcementOut) []string {
			return []string{a.CreatedAt.Format(time.RFC3339Nano), a.ID}
		})
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, out)
	}
}
