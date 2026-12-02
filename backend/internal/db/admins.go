package db

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/MRashedHossain/pocket/internal/models"
	"gorm.io/gorm"
)

// EnsureAdmins promotes the accounts registered under emails to admin, and
// records each promotion in admin_audit (admin_id NULL = the system). It
// runs on every start; accounts that are already admins are left alone, and
// an address with no account yet is promoted on a later start. Removing an
// address from the list does not demote anyone (see docs/ADMIN.md).
func EnsureAdmins(db *gorm.DB, emails []string) error {
	if len(emails) == 0 {
		return nil
	}
	lower := make([]string, 0, len(emails))
	for _, e := range emails {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
			lower = append(lower, e)
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var users []models.User
		if err := tx.Select("id", "email").
			Where("LOWER(email) IN ? AND role <> ?", lower, models.RoleAdmin).
			Find(&users).Error; err != nil {
			return fmt.Errorf("ensure admins: %w", err)
		}
		for _, u := range users {
			if err := tx.Model(&models.User{}).Where("id = ?", u.ID).UpdateColumn("role", models.RoleAdmin).Error; err != nil {
				return fmt.Errorf("ensure admins: %w", err)
			}
			detail, _ := json.Marshal(map[string]string{"source": "ADMIN_EMAILS", "email": u.Email})
			id := u.ID
			if err := tx.Create(&models.AdminAudit{Action: "grant_admin", TargetUserID: &id, Detail: string(detail)}).Error; err != nil {
				return fmt.Errorf("ensure admins: %w", err)
			}
			slog.Info("promoted to admin", "user_id", u.ID, "email", u.Email)
		}
		return nil
	})
}
