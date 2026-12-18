ALTER TABLE videos ADD COLUMN publish_notified_at TIMESTAMPTZ;
-- Existing scheduled posts are already visible; do not spam followers on the
-- first worker tick after deploying this migration.
UPDATE videos SET publish_notified_at = now()
WHERE publish_at IS NOT NULL AND publish_at <= now();

ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('reply', 'comment', 'follow', 'like', 'trigger', 'publish'));
