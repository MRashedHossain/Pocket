-- In-app notifications and the per-user switches for system notifications.

-- +goose Up
CREATE TABLE IF NOT EXISTS notifications (
    id         varchar(36) PRIMARY KEY,
    user_id    varchar(36) NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('budget_over', 'budget_near', 'iou_due', 'iou_overdue', 'admin')),
    title      text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    body       text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 1000),
    link       text,
    source     text NOT NULL CHECK (source IN ('system', 'admin')),
    sender_id  varchar(36) REFERENCES users (id) ON DELETE SET NULL,
    dedupe_key text,
    created_at timestamptz NOT NULL DEFAULT now(),
    read_at    timestamptz
);
-- The bell list, newest first.
CREATE INDEX IF NOT EXISTS idx_notifications_user_created ON notifications (user_id, created_at DESC, id DESC);
-- The unread badge.
CREATE INDEX IF NOT EXISTS idx_notifications_unread ON notifications (user_id) WHERE read_at IS NULL;
-- A system event is raised once per user (NULL keys never clash).
CREATE UNIQUE INDEX IF NOT EXISTS ux_notifications_dedupe ON notifications (user_id, dedupe_key);

ALTER TABLE user_settings ADD COLUMN IF NOT EXISTS notify_budget boolean NOT NULL DEFAULT true;
ALTER TABLE user_settings ADD COLUMN IF NOT EXISTS notify_iou boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE user_settings DROP COLUMN IF EXISTS notify_iou;
ALTER TABLE user_settings DROP COLUMN IF EXISTS notify_budget;
DROP TABLE IF EXISTS notifications;
