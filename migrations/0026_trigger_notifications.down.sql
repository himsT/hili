DELETE FROM notifications WHERE kind = 'trigger';
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('reply', 'comment', 'follow', 'like'));
