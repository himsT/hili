DELETE FROM notifications WHERE kind = 'message';
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('reply', 'comment', 'follow', 'like', 'trigger', 'publish'));
DROP TABLE IF EXISTS direct_messages;
DROP TABLE IF EXISTS conversations;
