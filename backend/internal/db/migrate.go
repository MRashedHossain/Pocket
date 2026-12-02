package db

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/MRashedHossain/pocket/migrations"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
	"gorm.io/gorm"
)

// Migrate applies the pending versioned migrations in backend/migrations
// (after AutoMigrate has created the tables), then the email index check. It
// fails loudly: a server that can't migrate must not start half-migrated.
//
// A Postgres advisory lock serialises concurrent starts, so two instances
// never apply the same migration twice.
func Migrate(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	results, err := p.Up(context.Background())
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	for _, r := range results {
		slog.Info("migration applied", "version", r.Source.Version, "file", r.Source.Path, "took", r.Duration.Round(time.Millisecond).String())
	}
	return db.Transaction(normaliseEmails)
}

// normaliseEmails lower-cases stored emails and makes them unique ignoring
// case. If two accounts differ only by case they are left alone (an admin
// must merge them) and the index is skipped with a warning. It runs on every
// start rather than as a versioned migration, so the index is created on the
// first start after the clash is resolved.
func normaliseEmails(tx *gorm.DB) error {
	var clashes int64
	if err := tx.Raw(`SELECT COUNT(*) FROM (SELECT LOWER(TRIM(email)) FROM users
		GROUP BY LOWER(TRIM(email)) HAVING COUNT(*) > 1) d`).Scan(&clashes).Error; err != nil {
		return fmt.Errorf("migrate emails: %w", err)
	}
	if err := tx.Exec(`UPDATE users u SET email = LOWER(TRIM(u.email))
		WHERE u.email <> LOWER(TRIM(u.email))
		  AND NOT EXISTS (SELECT 1 FROM users o WHERE o.id <> u.id AND LOWER(TRIM(o.email)) = LOWER(TRIM(u.email)))`).Error; err != nil {
		return fmt.Errorf("migrate emails: %w", err)
	}
	if clashes > 0 {
		slog.Warn("emails registered more than once with different letter case; merge those accounts, "+
			"then restart to enforce case-insensitive unique emails", "count", clashes)
		return nil
	}
	if err := tx.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS ux_users_email_lower ON users (LOWER(email))`).Error; err != nil {
		return fmt.Errorf("migrate emails: %w", err)
	}
	return nil
}
