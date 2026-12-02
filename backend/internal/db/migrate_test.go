package db_test

import (
	"testing"

	"github.com/MRashedHossain/pocket/internal/db"
	"github.com/MRashedHossain/pocket/internal/testutil"
)

// Dirty data written before the constraints existed must be cleaned up, and
// running the migration again must be a no-op.
func TestMigrateCleansLegacyData(t *testing.T) {
	env := testutil.New(t)
	g := env.DB
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := g.Exec(sql, args...).Error; err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// Simulate a database from before versioned migrations: no goose history
	// and no unique indexes.
	exec(`DROP TABLE IF EXISTS goose_db_version`)
	for _, ix := range []string{"ux_expense_categories_user_name", "ux_income_categories_user_name",
		"ux_debt_categories_user_name", "ux_budgets_user_category_month", "ux_users_email_lower"} {
		exec(`DROP INDEX IF EXISTS ` + ix)
	}

	exec(`INSERT INTO users (id, name, email, hashed_password, created_at) VALUES
		('u1', 'Mixed', 'Mixed.Case@Example.com', 'x', now())`)
	exec(`INSERT INTO expense_categories (id, user_id, name) VALUES
		('a', 'u1', 'Food'), ('b', 'u1', 'food'), ('c', 'u1', 'FOOD'), ('d', 'u1', 'Bills')`)
	exec(`INSERT INTO expenses (id, user_id, date, category, amount, note) VALUES
		('e1', 'u1', '2026-12-01', 'food', 10, 'Unspecified'),
		('e2', 'u1', '2026-12-01', 'FOOD', 20, 'Lunch')`)
	exec(`INSERT INTO incomes (id, user_id, date, category, amount, note) VALUES
		('i1', 'u1', '2026-12-01', 'Salary', 10, 'Unspecified')`)
	exec(`INSERT INTO budgets (id, user_id, category, month, "limit") VALUES
		('b1', 'u1', 'Food', '2026-12', 100), ('b2', 'u1', 'food', '2026-12', 300), ('b3', 'u1', 'Bills', '2026-12', 50)`)

	for run := 1; run <= 2; run++ {
		if err := db.Migrate(g); err != nil {
			t.Fatalf("migrate run %d: %v", run, err)
		}
	}

	var catNames []string
	g.Raw(`SELECT name FROM expense_categories WHERE user_id = 'u1' ORDER BY name`).Scan(&catNames)
	if len(catNames) != 2 || catNames[0] != "Bills" || catNames[1] != "Food" {
		t.Fatalf("categories = %v, want [Bills Food]", catNames)
	}
	var expCats []string
	g.Raw(`SELECT DISTINCT category FROM expenses WHERE user_id = 'u1'`).Scan(&expCats)
	if len(expCats) != 1 || expCats[0] != "Food" {
		t.Fatalf("expense categories = %v, want [Food]", expCats)
	}
	var notes []string
	g.Raw(`SELECT note FROM expenses UNION ALL SELECT note FROM incomes ORDER BY 1`).Scan(&notes)
	if len(notes) != 3 || notes[0] != "" || notes[1] != "" || notes[2] != "Lunch" {
		t.Fatalf("notes = %q", notes)
	}
	var limits []int
	g.Raw(`SELECT "limit" FROM budgets WHERE user_id = 'u1' AND category = 'Food'`).Scan(&limits)
	if len(limits) != 1 || limits[0] != 300 {
		t.Fatalf("Food budgets = %v, want the single highest limit [300]", limits)
	}
	var email string
	g.Raw(`SELECT email FROM users WHERE id = 'u1'`).Scan(&email)
	if email != "mixed.case@example.com" {
		t.Fatalf("email = %q", email)
	}

	// Constraints are now enforced.
	if err := g.Exec(`INSERT INTO expense_categories (id, user_id, name) VALUES ('z', 'u1', 'bills')`).Error; err == nil {
		t.Fatal("duplicate category (case-insensitive) was accepted")
	}
	if err := g.Exec(`INSERT INTO users (id, name, email, hashed_password, created_at) VALUES ('u2', 'X', 'MIXED.case@example.com', 'x', now())`).Error; err == nil {
		t.Fatal("duplicate email (case-insensitive) was accepted")
	}
}

func TestMigrateSkipsEmailIndexWhenAccountsClash(t *testing.T) {
	env := testutil.New(t)
	g := env.DB
	g.Exec(`DROP INDEX IF EXISTS ux_users_email_lower`)
	g.Exec(`INSERT INTO users (id, name, email, hashed_password, created_at) VALUES
		('u1', 'A', 'dup@example.com', 'x', now()), ('u2', 'B', 'DUP@example.com', 'x', now())`)

	if err := db.Migrate(g); err != nil {
		t.Fatalf("migrate must not fail on clashing emails: %v", err)
	}
	var emails []string
	g.Raw(`SELECT email FROM users ORDER BY id`).Scan(&emails)
	if emails[0] != "dup@example.com" || emails[1] != "DUP@example.com" {
		t.Fatalf("clashing accounts must be left alone, got %v", emails)
	}
}

// Each versioned migration is recorded once; a restart applies nothing new.
func TestMigrationsAreRecordedOnce(t *testing.T) {
	env := testutil.New(t)
	count := func() (n int64) {
		env.DB.Raw(`SELECT COUNT(*) FROM goose_db_version WHERE version_id > 0 AND is_applied`).Scan(&n)
		return n
	}
	before := count()
	if before == 0 {
		t.Fatal("no migrations recorded after start")
	}
	if err := db.Migrate(env.DB); err != nil {
		t.Fatal(err)
	}
	if after := count(); after != before {
		t.Fatalf("restart recorded %d more migrations", after-before)
	}
}

// A rollback deploy runs an older binary against a database a newer one has
// already migrated. It must still start.
func TestOlderBinaryStartsOnNewerDatabase(t *testing.T) {
	env := testutil.New(t)
	if err := env.DB.Exec(`INSERT INTO goose_db_version (version_id, is_applied) VALUES (9999, true)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(env.DB); err != nil {
		t.Fatalf("migrate with a newer database: %v", err)
	}
}
