package handlers

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MRashedHossain/pocket/internal/cache"
	"github.com/MRashedHossain/pocket/internal/mail"
	"github.com/MRashedHossain/pocket/internal/middleware"
	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Admin endpoints return account metadata only (decision D6): never amounts,
// notes or categories. entryCount is the one number about a user's data, and
// it is a count of rows, not of money.

const (
	adminStatsKey   = "admin:stats"
	adminStatsTTL   = 60 * time.Second
	resetLinkTTL    = 24 * time.Hour
	maxBlockReason  = 200
	adminAuditShown = 20
)

// ── Stats ────────────────────────────────────────────────────────────────────

type adminStats struct {
	TotalUsers   int64 `json:"totalUsers"`
	ActiveUsers  int64 `json:"activeUsers"`
	BlockedUsers int64 `json:"blockedUsers"`
	NewThisWeek  int64 `json:"newThisWeek"`
}

// AdminStats: counts for the admin dashboard header. A user is active when
// not blocked and seen within activeDays. With caching on (CACHE_TTL_SECONDS
// > 0) the counts are kept for 60 s; block, unblock and reset clear them.
func AdminStats(db *gorm.DB, activeDays int, cached bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if v, ok := cache.Get(adminStatsKey); cached && ok {
			c.JSON(http.StatusOK, v)
			return
		}
		now := time.Now()
		var out adminStats
		err := db.Model(&models.User{}).Select(`
			COUNT(*) AS total_users,
			COUNT(*) FILTER (WHERE blocked_at IS NULL AND last_seen_at >= ?) AS active_users,
			COUNT(*) FILTER (WHERE blocked_at IS NOT NULL) AS blocked_users,
			COUNT(*) FILTER (WHERE created_at >= ?) AS new_this_week`,
			now.AddDate(0, 0, -activeDays), now.AddDate(0, 0, -7)).
			Scan(&out).Error
		if dbErr(c, err) {
			return
		}
		if cached {
			cache.Set(adminStatsKey, out, adminStatsTTL)
		}
		c.JSON(http.StatusOK, out)
	}
}

// ── User list ────────────────────────────────────────────────────────────────

type adminUserRow struct {
	ID            string
	Name          string
	Email         string
	Role          string
	CreatedAt     time.Time
	LastSeenAt    *time.Time
	BlockedAt     *time.Time
	BlockedReason string
	EntryCount    int64
	ResetPending  bool
	Status        string
}

type adminUserOut struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Email         string     `json:"email"`
	Role          string     `json:"role"`
	Status        string     `json:"status"` // active, inactive or blocked
	CreatedAt     time.Time  `json:"createdAt"`
	LastSeenAt    *time.Time `json:"lastSeenAt"`
	Blocked       bool       `json:"blocked"`
	BlockedAt     *time.Time `json:"blockedAt"`
	BlockedReason string     `json:"blockedReason"`
	EntryCount    int64      `json:"entryCount"`
	// ResetPending: an unused, unexpired reset link exists ("must reset").
	ResetPending bool `json:"resetPending"`
}

func (r adminUserRow) out() adminUserOut {
	return adminUserOut{ID: r.ID, Name: r.Name, Email: r.Email, Role: r.Role, Status: r.Status, CreatedAt: r.CreatedAt,
		LastSeenAt: r.LastSeenAt, Blocked: r.BlockedAt != nil, BlockedAt: r.BlockedAt,
		BlockedReason: r.BlockedReason, EntryCount: r.EntryCount, ResetPending: r.ResetPending}
}

// adminUserSelect reads a user plus a few per-row facts. The subqueries sit
// in the SELECT list, so Postgres runs them only for the rows a page returns,
// each through an index on user_id: one statement per page, whatever the
// number of users. Bind the active cutoff (now - activeDays) to the ?.
const adminUserSelect = `u.id, u.name, u.email, u.role, u.created_at, u.last_seen_at, u.blocked_at, u.blocked_reason,
	CASE WHEN u.blocked_at IS NOT NULL THEN 'blocked'
	     WHEN u.last_seen_at >= ? THEN 'active' ELSE 'inactive' END AS status,
	(SELECT COUNT(*) FROM expenses x WHERE x.user_id = u.id) +
	(SELECT COUNT(*) FROM incomes x WHERE x.user_id = u.id) AS entry_count,
	EXISTS (SELECT 1 FROM password_resets r
	         WHERE r.user_id = u.id AND r.used_at IS NULL AND r.expires_at > now()) AS reset_pending`

func activeCutoff(activeDays int) time.Time { return time.Now().AddDate(0, 0, -activeDays) }

// adminUserCursor: (last_seen_at or "" for never seen, id). The order is
// last_seen_at DESC NULLS LAST, id, matching idx_users_last_seen.
var adminUserCursor = cursorSpec{n: 2}

// likeEscape makes s match literally inside an ILIKE pattern.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ListAdminUsers: GET /admin/users?status=active|inactive|blocked|all&q=&limit=&cursor=
func ListAdminUsers(db *gorm.DB, activeDays int) gin.HandlerFunc {
	return func(c *gin.Context) {
		pg, ok := parsePage(c, adminUserCursor)
		if !ok {
			return
		}
		cutoff := activeCutoff(activeDays)
		q := db.Table("users u").Select(adminUserSelect, cutoff)
		switch c.DefaultQuery("status", "active") {
		case "active":
			q = q.Where("u.blocked_at IS NULL AND u.last_seen_at >= ?", cutoff)
		case "inactive":
			q = q.Where("u.blocked_at IS NULL AND (u.last_seen_at IS NULL OR u.last_seen_at < ?)", cutoff)
		case "blocked":
			q = q.Where("u.blocked_at IS NOT NULL")
		case "all":
		default:
			validationErr(c, "status must be one of: active inactive blocked all")
			return
		}
		if s := strings.TrimSpace(c.Query("q")); s != "" {
			if utf8.RuneCountInString(s) < 2 {
				validationErr(c, "q must be at least 2 characters")
				return
			}
			pat := "%" + likeEscape(s) + "%"
			q = q.Where("(u.name ILIKE ? OR u.email ILIKE ?)", pat, pat)
		}
		if k := pg.after; k != nil {
			if k[0] == "" {
				q = q.Where("u.last_seen_at IS NULL AND u.id > ?", k[1])
			} else {
				if _, err := time.Parse(time.RFC3339Nano, k[0]); err != nil {
					validationErr(c, "cursor is not valid")
					return
				}
				q = q.Where(`(u.last_seen_at < ?::timestamptz OR (u.last_seen_at = ?::timestamptz AND u.id > ?)
					OR u.last_seen_at IS NULL)`, k[0], k[0], k[1])
			}
		}
		var rows []adminUserRow
		if dbErr(c, q.Order("u.last_seen_at DESC NULLS LAST, u.id").Limit(pg.limit+1).Scan(&rows).Error) {
			return
		}
		rows = setNextCursor(c, pg, rows, func(r adminUserRow) []string {
			if r.LastSeenAt == nil {
				return []string{"", r.ID}
			}
			return []string{r.LastSeenAt.Format(time.RFC3339Nano), r.ID}
		})
		out := make([]adminUserOut, len(rows))
		for i, r := range rows {
			out[i] = r.out()
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, out)
	}
}

// loadAdminUser reads one user for the admin API; false means it answered 404 or 500.
func loadAdminUser(c *gin.Context, db *gorm.DB, id string, activeDays int) (adminUserRow, bool) {
	var rows []adminUserRow
	if dbErr(c, db.Table("users u").Select(adminUserSelect, activeCutoff(activeDays)).Where("u.id = ?", id).Limit(1).Scan(&rows).Error) {
		return adminUserRow{}, false
	}
	if len(rows) == 0 {
		notFound(c, "User")
		return adminUserRow{}, false
	}
	return rows[0], true
}

type auditOut struct {
	Action    string          `json:"action"`
	AdminName *string         `json:"adminName"` // nil: the system, or a deleted admin
	Detail    json.RawMessage `json:"detail"`
	CreatedAt time.Time       `json:"createdAt"`
}

// GetAdminUser: GET /admin/users/:id — the list fields plus the last 20
// admin actions on that user.
func GetAdminUser(db *gorm.DB, activeDays int) gin.HandlerFunc {
	return func(c *gin.Context) {
		row, ok := loadAdminUser(c, db, c.Param("id"), activeDays)
		if !ok {
			return
		}
		var audit []struct {
			Action    string
			AdminName *string
			Detail    string
			CreatedAt time.Time
		}
		if dbErr(c, db.Raw(`SELECT a.action, adm.name AS admin_name, a.detail::text AS detail, a.created_at
			  FROM admin_audit a LEFT JOIN users adm ON adm.id = a.admin_id
			 WHERE a.target_user_id = ? ORDER BY a.created_at DESC, a.id DESC LIMIT ?`, row.ID, adminAuditShown).
			Scan(&audit).Error) {
			return
		}
		out := struct {
			adminUserOut
			Audit []auditOut `json:"audit"`
		}{adminUserOut: row.out(), Audit: make([]auditOut, len(audit))}
		for i, a := range audit {
			out.Audit[i] = auditOut{Action: a.Action, AdminName: a.AdminName, Detail: json.RawMessage(a.Detail), CreatedAt: a.CreatedAt}
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, out)
	}
}

// ── Block / unblock ──────────────────────────────────────────────────────────

func writeAudit(tx *gorm.DB, adminID, action, targetID string, detail any) error {
	raw, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	return tx.Create(&models.AdminAudit{AdminID: &adminID, Action: action, TargetUserID: &targetID, Detail: string(raw)}).Error
}

// forgetAccount drops every cached trace of the user on this server: the auth
// row (so a block or new password applies on the next request) and their
// cached responses. Other servers catch up within CACHE_TTL_SECONDS.
func forgetAccount(userID string) {
	middleware.ForgetUser(userID)
	cache.BustUser(userID)
	cache.Invalidate(adminStatsKey)
}

var errAdminConflict = errors.New("conflict")

// lockTarget loads the target row FOR UPDATE inside tx.
func lockTarget(tx *gorm.DB, id string) (models.User, error) {
	var u models.User
	res := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id", "role", "blocked_at").Where("id = ?", id).Limit(1).Find(&u)
	if res.Error == nil && res.RowsAffected == 0 {
		return u, gorm.ErrRecordNotFound
	}
	return u, res.Error
}

// BlockUser: POST /admin/users/:id/block {reason}. Sets blocked_at and the
// reason and bumps token_version (so unblocking doesn't revive old
// sessions), in one transaction with the audit row. Blocking a blocked user
// changes nothing. Admins can't block themselves or another admin.
func BlockUser(db *gorm.DB, activeDays int) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Reason string `json:"reason" binding:"required"`
		}
		if !bindJSON(c, &body) {
			return
		}
		reason, msg := cleanName("reason", body.Reason, maxBlockReason)
		if msg != "" {
			validationErr(c, msg)
			return
		}
		admin := currentUser(c)
		id := c.Param("id")
		var conflict string
		err := db.Transaction(func(tx *gorm.DB) error {
			target, err := lockTarget(tx, id)
			if err != nil {
				return err
			}
			switch {
			case target.ID == admin.ID:
				conflict = "You can't block your own account."
				return errAdminConflict
			case target.IsAdmin():
				conflict = "Admins can't be blocked. Remove the admin role first."
				return errAdminConflict
			case target.IsBlocked():
				return nil // idempotent
			}
			if err := tx.Model(&models.User{}).Where("id = ?", id).Updates(map[string]any{
				"blocked_at": time.Now(), "blocked_reason": reason,
				"token_version": gorm.Expr("token_version + 1"),
			}).Error; err != nil {
				return err
			}
			return writeAudit(tx, admin.ID, "block", id, map[string]string{"reason": reason})
		})
		if !adminTxErr(c, err, conflict) {
			return
		}
		forgetAccount(id)
		if row, ok := loadAdminUser(c, db, id, activeDays); ok {
			c.JSON(http.StatusOK, row.out())
		}
	}
}

// UnblockUser: POST /admin/users/:id/unblock. Clears the block; the user
// signs in again (old sessions stay ended). Idempotent.
func UnblockUser(db *gorm.DB, activeDays int) gin.HandlerFunc {
	return func(c *gin.Context) {
		admin := currentUser(c)
		id := c.Param("id")
		err := db.Transaction(func(tx *gorm.DB) error {
			target, err := lockTarget(tx, id)
			if err != nil {
				return err
			}
			if !target.IsBlocked() {
				return nil
			}
			if err := tx.Model(&models.User{}).Where("id = ?", id).
				Updates(map[string]any{"blocked_at": nil, "blocked_reason": ""}).Error; err != nil {
				return err
			}
			return writeAudit(tx, admin.ID, "unblock", id, map[string]string{})
		})
		if !adminTxErr(c, err, "") {
			return
		}
		forgetAccount(id)
		if row, ok := loadAdminUser(c, db, id, activeDays); ok {
			c.JSON(http.StatusOK, row.out())
		}
	}
}

// adminTxErr answers for a failed admin transaction; true means it succeeded.
func adminTxErr(c *gin.Context, err error, conflict string) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, gorm.ErrRecordNotFound):
		notFound(c, "User")
	case errors.Is(err, errAdminConflict):
		errResp(c, http.StatusConflict, "conflict", conflict)
	default:
		dbErr(c, err)
	}
	return false
}

// ── Password reset links (D3) ────────────────────────────────────────────────

// hashResetToken is what password_resets stores: the plain token never is.
func hashResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateResetLink: POST /admin/users/:id/reset-password [{"delivery": "email"}].
// Makes a one-time link valid for 24 h; earlier unused links for the user
// stop working. Only the token's hash is stored, and the audit row doesn't
// contain it. publicURL, when set, makes resetUrl absolute.
//
// By default the link is returned once for the admin to pass on. With
// delivery "email" (needs SMTP_URL) it is mailed to the account's address
// instead and not returned at all; if sending fails the link is withdrawn.
func CreateResetLink(db *gorm.DB, publicURL string, mailer mail.Mailer) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Delivery string `json:"delivery"`
		}
		if c.Request.ContentLength != 0 && !bindJSON(c, &body) {
			return
		}
		switch body.Delivery {
		case "", "copy":
			body.Delivery = "copy"
		case "email":
			if mailer == nil {
				errResp(c, http.StatusConflict, "mail_disabled", "Email is not set up on this server. Copy the link instead.")
				return
			}
		default:
			validationErr(c, "delivery must be one of: copy email")
			return
		}
		admin := currentUser(c)
		id := c.Param("id")
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			errResp(c, http.StatusInternalServerError, "server_error", "Could not create a reset link")
			return
		}
		token := base64.RawURLEncoding.EncodeToString(raw)
		expires := time.Now().Add(resetLinkTTL)
		var target models.User
		reset := models.PasswordReset{UserID: id, TokenHash: hashResetToken(token), CreatedBy: &admin.ID, ExpiresAt: expires}
		err := db.Transaction(func(tx *gorm.DB) error {
			if _, err := lockTarget(tx, id); err != nil {
				return err
			}
			if err := tx.Select("id", "name", "email").Where("id = ?", id).Take(&target).Error; err != nil {
				return err
			}
			if err := tx.Where("user_id = ? AND used_at IS NULL", id).Delete(&models.PasswordReset{}).Error; err != nil {
				return err
			}
			if err := tx.Create(&reset).Error; err != nil {
				return err
			}
			return writeAudit(tx, admin.ID, "reset_password", id, map[string]string{
				"expiresAt": expires.UTC().Format(time.RFC3339), "delivery": body.Delivery})
		})
		if !adminTxErr(c, err, "") {
			return
		}
		cache.Invalidate(adminStatsKey)
		link := publicURL + "/reset-password/" + token
		c.Header("Cache-Control", "no-store")
		if body.Delivery == "copy" {
			c.JSON(http.StatusCreated, gin.H{"resetUrl": link, "expiresAt": expires})
			return
		}
		if err := mailer.Send(c.Request.Context(), target.Email, "Reset your Pocket password", resetEmail(target.Name, link)); err != nil {
			slog.WarnContext(c.Request.Context(), "reset link email failed", "err", err, "user_id", id,
				"request_id", c.GetString(middleware.RequestIDKey))
			// Nobody has the link now: withdraw it so it can't linger.
			_ = db.Delete(&models.PasswordReset{}, "id = ?", reset.ID).Error
			errResp(c, http.StatusBadGateway, "mail_failed", "The email could not be sent. Try again, or copy the link instead.")
			return
		}
		c.JSON(http.StatusCreated, gin.H{"emailed": true, "sentTo": maskEmail(target.Email), "expiresAt": expires})
	}
}

func resetEmail(name, link string) string {
	return "Hi " + name + ",\n\n" +
		"A Pocket admin made this link so you can choose a new password:\n\n" +
		link + "\n\n" +
		"It works once and expires in 24 hours. Your old password stops working when you set the new one, " +
		"and you will be signed out on every device.\n\n" +
		"If you didn't ask for this, you can ignore this email.\n\n— Pocket\n"
}

// maskEmail turns "nayeem@pocket.app" into "n•••@pocket.app".
func maskEmail(email string) string {
	at := strings.LastIndexByte(email, '@')
	if at < 1 {
		return "•••"
	}
	first, _ := utf8.DecodeRuneInString(email)
	return string(first) + "•••" + email[at:]
}

const invalidResetMsg = "This reset link is invalid or has expired. Ask for a new one."

// openReset finds the usable reset row for token (unused, unexpired, user not
// blocked), locking it when tx is in a transaction.
func openReset(tx *gorm.DB, token string, lock bool) (models.PasswordReset, string, error) {
	var row struct {
		models.PasswordReset
		Email string
	}
	q := tx.Table("password_resets r").Select("r.*, u.email").
		Joins("JOIN users u ON u.id = r.user_id AND u.blocked_at IS NULL").
		Where("r.token_hash = ? AND r.used_at IS NULL AND r.expires_at > now()", hashResetToken(token))
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "r"}})
	}
	res := q.Limit(1).Scan(&row)
	if res.Error == nil && res.RowsAffected == 0 {
		return row.PasswordReset, "", gorm.ErrRecordNotFound
	}
	return row.PasswordReset, row.Email, res.Error
}

// CheckResetLink: GET /auth/reset-password/:token (public) -> {valid, email}
// with the email masked, so the page can say whose password it is changing.
func CheckResetLink(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		_, email, err := openReset(db, c.Param("token"), false)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusOK, gin.H{"valid": false, "email": ""})
			return
		}
		if dbErr(c, err) {
			return
		}
		c.JSON(http.StatusOK, gin.H{"valid": true, "email": maskEmail(email)})
	}
}

// ResetPassword: POST /auth/reset-password {token, password} (public). Sets
// the new password, uses up the link and ends every session, in one
// transaction. Any unusable token gets the same 400 invalid_token.
func ResetPassword(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Token    string `json:"token" binding:"required"`
			Password string `json:"password" binding:"required,min=6"`
		}
		if !bindJSON(c, &body) {
			return
		}
		var userID string
		err := db.Transaction(func(tx *gorm.DB) error {
			reset, _, err := openReset(tx, body.Token, true)
			if err != nil {
				return err
			}
			hash, err := hashPassword(body.Password)
			if err != nil {
				return err
			}
			if err := tx.Model(&models.User{}).Where("id = ?", reset.UserID).Updates(map[string]any{
				"hashed_password": hash, "token_version": gorm.Expr("token_version + 1"),
			}).Error; err != nil {
				return err
			}
			userID = reset.UserID
			return tx.Model(&models.PasswordReset{}).Where("id = ?", reset.ID).UpdateColumn("used_at", time.Now()).Error
		})
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errResp(c, http.StatusBadRequest, "invalid_token", invalidResetMsg)
			return
		}
		if dbErr(c, err) {
			return
		}
		forgetAccount(userID)
		c.Status(http.StatusNoContent)
	}
}
