// Package migrations holds the versioned SQL migrations, applied in order by
// goose on every start (internal/db.Migrate). Each file runs once per
// database and is recorded in goose_db_version.
//
// Tables and columns still come from GORM AutoMigrate, which runs first;
// these files carry the data fixes and the indexes and constraints that
// AutoMigrate can't express. Never edit a migration that has shipped: add a
// new file with the next number.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
