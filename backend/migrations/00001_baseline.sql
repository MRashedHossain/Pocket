-- Baseline: the data fixes and indexes that used to run on every start from
-- internal/db/migrate.go. Every statement is idempotent, so a database that
-- already had them applied the old way goes through unchanged.

-- +goose Up

-- Contributions recorded before the credit/debit split count as debit.
UPDATE contributions SET kind = 'debit' WHERE kind IS NULL OR kind = '';

-- Notes used to default to the literal 'Unspecified'; empty now means none.
UPDATE expenses SET note = '' WHERE note = 'Unspecified' OR note IS NULL;
UPDATE incomes SET note = '' WHERE note = 'Unspecified' OR note IS NULL;

-- Categories whose names differ only by case are merged per user: entries
-- point at the oldest one, the others are deleted, and (user_id, lower(name))
-- becomes unique.

UPDATE expenses e SET category = keep.name
FROM (SELECT id, user_id, name, LOWER(name) AS lname,
        ROW_NUMBER() OVER (PARTITION BY user_id, LOWER(name) ORDER BY id) AS rn FROM expense_categories) keep,
     (SELECT id, user_id, name, LOWER(name) AS lname,
        ROW_NUMBER() OVER (PARTITION BY user_id, LOWER(name) ORDER BY id) AS rn FROM expense_categories) dup
WHERE keep.rn = 1 AND dup.rn > 1 AND keep.user_id = dup.user_id AND keep.lname = dup.lname
  AND e.user_id = dup.user_id AND e.category = dup.name AND dup.name <> keep.name;

UPDATE budgets e SET category = keep.name
FROM (SELECT id, user_id, name, LOWER(name) AS lname,
        ROW_NUMBER() OVER (PARTITION BY user_id, LOWER(name) ORDER BY id) AS rn FROM expense_categories) keep,
     (SELECT id, user_id, name, LOWER(name) AS lname,
        ROW_NUMBER() OVER (PARTITION BY user_id, LOWER(name) ORDER BY id) AS rn FROM expense_categories) dup
WHERE keep.rn = 1 AND dup.rn > 1 AND keep.user_id = dup.user_id AND keep.lname = dup.lname
  AND e.user_id = dup.user_id AND e.category = dup.name AND dup.name <> keep.name;

DELETE FROM expense_categories WHERE id IN (SELECT id FROM (SELECT id, user_id, name, LOWER(name) AS lname,
        ROW_NUMBER() OVER (PARTITION BY user_id, LOWER(name) ORDER BY id) AS rn FROM expense_categories) r WHERE r.rn > 1);
CREATE UNIQUE INDEX IF NOT EXISTS ux_expense_categories_user_name ON expense_categories (user_id, LOWER(name));

UPDATE incomes e SET category = keep.name
FROM (SELECT id, user_id, name, LOWER(name) AS lname,
        ROW_NUMBER() OVER (PARTITION BY user_id, LOWER(name) ORDER BY id) AS rn FROM income_categories) keep,
     (SELECT id, user_id, name, LOWER(name) AS lname,
        ROW_NUMBER() OVER (PARTITION BY user_id, LOWER(name) ORDER BY id) AS rn FROM income_categories) dup
WHERE keep.rn = 1 AND dup.rn > 1 AND keep.user_id = dup.user_id AND keep.lname = dup.lname
  AND e.user_id = dup.user_id AND e.category = dup.name AND dup.name <> keep.name;

DELETE FROM income_categories WHERE id IN (SELECT id FROM (SELECT id, user_id, name, LOWER(name) AS lname,
        ROW_NUMBER() OVER (PARTITION BY user_id, LOWER(name) ORDER BY id) AS rn FROM income_categories) r WHERE r.rn > 1);
CREATE UNIQUE INDEX IF NOT EXISTS ux_income_categories_user_name ON income_categories (user_id, LOWER(name));

UPDATE debts e SET category = keep.name
FROM (SELECT id, user_id, name, LOWER(name) AS lname,
        ROW_NUMBER() OVER (PARTITION BY user_id, LOWER(name) ORDER BY id) AS rn FROM debt_categories) keep,
     (SELECT id, user_id, name, LOWER(name) AS lname,
        ROW_NUMBER() OVER (PARTITION BY user_id, LOWER(name) ORDER BY id) AS rn FROM debt_categories) dup
WHERE keep.rn = 1 AND dup.rn > 1 AND keep.user_id = dup.user_id AND keep.lname = dup.lname
  AND e.user_id = dup.user_id AND e.category = dup.name AND dup.name <> keep.name;

DELETE FROM debt_categories WHERE id IN (SELECT id FROM (SELECT id, user_id, name, LOWER(name) AS lname,
        ROW_NUMBER() OVER (PARTITION BY user_id, LOWER(name) ORDER BY id) AS rn FROM debt_categories) r WHERE r.rn > 1);
CREATE UNIQUE INDEX IF NOT EXISTS ux_debt_categories_user_name ON debt_categories (user_id, LOWER(name));

-- One budget per (user, category, month): keep the highest limit.
DELETE FROM budgets b USING budgets o
WHERE b.user_id = o.user_id AND b.category = o.category AND b.month = o.month
  AND (o."limit" > b."limit" OR (o."limit" = b."limit" AND o.id < b.id));
CREATE UNIQUE INDEX IF NOT EXISTS ux_budgets_user_category_month ON budgets (user_id, category, month);

-- Per-user range scans for the aggregate and report queries.
CREATE INDEX IF NOT EXISTS idx_expenses_user_date ON expenses (user_id, date);
CREATE INDEX IF NOT EXISTS idx_incomes_user_date ON incomes (user_id, date);
CREATE INDEX IF NOT EXISTS idx_budgets_user_month ON budgets (user_id, month);
CREATE INDEX IF NOT EXISTS idx_debts_user ON debts (user_id);
CREATE INDEX IF NOT EXISTS idx_debts_user_kind ON debts (user_id, kind);
CREATE INDEX IF NOT EXISTS idx_payments_debt ON payments (debt_id);

-- +goose Down
-- The data fixes can't be undone; only the indexes are dropped.
DROP INDEX IF EXISTS idx_payments_debt;
DROP INDEX IF EXISTS idx_debts_user_kind;
DROP INDEX IF EXISTS idx_debts_user;
DROP INDEX IF EXISTS idx_budgets_user_month;
DROP INDEX IF EXISTS idx_incomes_user_date;
DROP INDEX IF EXISTS idx_expenses_user_date;
DROP INDEX IF EXISTS ux_budgets_user_category_month;
DROP INDEX IF EXISTS ux_debt_categories_user_name;
DROP INDEX IF EXISTS ux_income_categories_user_name;
DROP INDEX IF EXISTS ux_expense_categories_user_name;
