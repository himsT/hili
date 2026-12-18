DELETE FROM notifications WHERE kind = 'publish';
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('reply', 'comment', 'follow', 'like', 'trigger'));
ALTER TABLE videos DROP COLUMN IF EXISTS publish_notified_at;
