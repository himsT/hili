-- Account notifications for replies, comments, follows and likes.
--
-- Notifications belong to the recipient account. Inserts go through a definer
-- function because the actor's request scope cannot pass the recipient's RLS
-- check. Reads and updates stay scoped to the signed-in account.

CREATE TABLE notifications (
    id         BIGSERIAL PRIMARY KEY,
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    actor_uid  BIGINT NOT NULL REFERENCES accounts(uid) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('reply', 'comment', 'follow', 'like')),
    video_id   BIGINT REFERENCES videos(id) ON DELETE CASCADE,
    comment_id BIGINT REFERENCES profile_comments(id) ON DELETE CASCADE,
    read_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX notifications_account_idx ON notifications (account_id, created_at DESC);
CREATE INDEX notifications_unread_idx ON notifications (account_id) WHERE read_at IS NULL;

ALTER TABLE notifications ENABLE ROW LEVEL SECURITY;
ALTER TABLE notifications FORCE ROW LEVEL SECURITY;
CREATE POLICY notifications_own ON notifications
    FOR ALL TO hili_app
    USING (account_id = app_current_account())
    WITH CHECK (account_id = app_current_account());

GRANT SELECT, UPDATE ON notifications TO hili_app;
GRANT USAGE, SELECT ON SEQUENCE notifications_id_seq TO hili_app;

CREATE OR REPLACE FUNCTION notify_account(
    p_account_id BIGINT,
    p_actor_uid BIGINT,
    p_kind TEXT,
    p_video_id BIGINT,
    p_comment_id BIGINT
)
RETURNS BIGINT
LANGUAGE sql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    INSERT INTO notifications (account_id, actor_uid, kind, video_id, comment_id)
    SELECT p_account_id, p_actor_uid, p_kind, p_video_id, p_comment_id
    WHERE p_account_id IS NOT NULL
      AND p_actor_uid IS NOT NULL
      AND p_account_id <> (SELECT id FROM accounts WHERE uid = p_actor_uid)
    RETURNING id;
$$;

REVOKE ALL ON FUNCTION notify_account(BIGINT, BIGINT, TEXT, BIGINT, BIGINT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION notify_account(BIGINT, BIGINT, TEXT, BIGINT, BIGINT) TO hili_app;
