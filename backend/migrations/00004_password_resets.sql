-- One-time password reset links that an admin creates and hands to the user
-- (decision D3). Only the sha256 of the token is stored.

-- +goose Up
CREATE TABLE IF NOT EXISTS password_resets (
    id         varchar(36) PRIMARY KEY,
    user_id    varchar(36) NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash char(64) NOT NULL UNIQUE,
    created_by varchar(36) REFERENCES users (id) ON DELETE SET NULL,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
-- Open links per user: "invalidate earlier links" and the admin list's
-- "must reset" flag both look these up.
CREATE INDEX IF NOT EXISTS idx_password_resets_open ON password_resets (user_id) WHERE used_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS password_resets;
