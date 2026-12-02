-- Announcements: one admin message to every active user, sent by a
-- background job that records its progress here.

-- +goose Up
CREATE TABLE IF NOT EXISTS announcements (
    id          varchar(36) PRIMARY KEY,
    admin_id    varchar(36) REFERENCES users (id) ON DELETE SET NULL,
    title       text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    body        text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 1000),
    link        text,
    status      text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'sending', 'done', 'failed')),
    total       integer NOT NULL DEFAULT 0,
    sent        integer NOT NULL DEFAULT 0,
    created_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);
CREATE INDEX IF NOT EXISTS idx_announcements_created ON announcements (created_at DESC, id DESC);

ALTER TABLE admin_audit DROP CONSTRAINT IF EXISTS admin_audit_action_check;
ALTER TABLE admin_audit ADD CONSTRAINT admin_audit_action_check
    CHECK (action IN ('block', 'unblock', 'reset_password', 'notify', 'grant_admin', 'announce'));
CREATE INDEX IF NOT EXISTS idx_admin_audit_created ON admin_audit (created_at DESC, id DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_admin_audit_created;
ALTER TABLE admin_audit DROP CONSTRAINT IF EXISTS admin_audit_action_check;
ALTER TABLE admin_audit ADD CONSTRAINT admin_audit_action_check
    CHECK (action IN ('block', 'unblock', 'reset_password', 'notify', 'grant_admin'));
DROP TABLE IF EXISTS announcements;
