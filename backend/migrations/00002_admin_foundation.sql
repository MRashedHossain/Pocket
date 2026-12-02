-- Roles, blocking, last-seen tracking and the admin audit log.
-- AutoMigrate (which runs first) may already have added the user columns from
-- the model, so every ADD COLUMN is IF NOT EXISTS.

-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS role varchar(16) NOT NULL DEFAULT 'user';
ALTER TABLE users ADD COLUMN IF NOT EXISTS blocked_at timestamptz;
ALTER TABLE users ADD COLUMN IF NOT EXISTS blocked_reason text NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_seen_at timestamptz;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('user', 'admin'));
CREATE INDEX IF NOT EXISTS idx_users_last_seen ON users (last_seen_at DESC NULLS LAST, id);

CREATE TABLE IF NOT EXISTS admin_audit (
    id             varchar(36) PRIMARY KEY,
    admin_id       varchar(36) REFERENCES users (id) ON DELETE SET NULL,
    action         text NOT NULL CHECK (action IN ('block', 'unblock', 'reset_password', 'notify', 'grant_admin')),
    target_user_id varchar(36) REFERENCES users (id) ON DELETE SET NULL,
    detail         jsonb NOT NULL DEFAULT '{}',
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_admin_audit_target ON admin_audit (target_user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS admin_audit;
DROP INDEX IF EXISTS idx_users_last_seen;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users DROP COLUMN IF EXISTS last_seen_at;
ALTER TABLE users DROP COLUMN IF EXISTS blocked_reason;
ALTER TABLE users DROP COLUMN IF EXISTS blocked_at;
ALTER TABLE users DROP COLUMN IF EXISTS role;
