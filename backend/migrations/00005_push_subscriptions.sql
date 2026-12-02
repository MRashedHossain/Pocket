-- Web Push (opt-in per device) and the switch for system alerts on push.

-- +goose Up
CREATE TABLE IF NOT EXISTS push_subscriptions (
    id           varchar(36) PRIMARY KEY,
    user_id      varchar(36) NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    endpoint     text NOT NULL UNIQUE CHECK (char_length(endpoint) <= 2000),
    p256dh       text NOT NULL,
    auth         text NOT NULL,
    user_agent   text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz
);
CREATE INDEX IF NOT EXISTS idx_push_subscriptions_user ON push_subscriptions (user_id);

-- Admin messages always go to push; budget and IOU alerts only when this is on.
ALTER TABLE user_settings ADD COLUMN IF NOT EXISTS push_system boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE user_settings DROP COLUMN IF EXISTS push_system;
DROP TABLE IF EXISTS push_subscriptions;
