CREATE TABLE follows (
    id                  BIGSERIAL PRIMARY KEY,
    follower_profile_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    target_uid          BIGINT NOT NULL REFERENCES accounts(uid) ON DELETE CASCADE,
    group_id            BIGINT REFERENCES interaction_groups(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (follower_profile_id, target_uid)
);

CREATE INDEX follows_target_idx ON follows (target_uid);
CREATE INDEX follows_follower_idx ON follows (follower_profile_id, created_at DESC);

ALTER TABLE follows ENABLE ROW LEVEL SECURITY;
ALTER TABLE follows FORCE ROW LEVEL SECURITY;
CREATE POLICY follows_owner ON follows
    FOR ALL TO hili_app
    USING (follower_profile_id = app_current_profile())
    WITH CHECK (follower_profile_id = app_current_profile());

GRANT SELECT, INSERT, UPDATE, DELETE ON follows TO hili_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON follows TO hili_admin;
GRANT USAGE, SELECT ON SEQUENCE follows_id_seq TO hili_app, hili_admin;

-- Public counts only. Individual follow rows stay behind RLS.
CREATE OR REPLACE FUNCTION user_follow_stats(p_uid BIGINT)
RETURNS TABLE (followers BIGINT, following BIGINT)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT
        (SELECT count(*) FROM follows f
           JOIN profiles p ON p.id = f.follower_profile_id
          WHERE f.target_uid = p_uid AND p.deleted_at IS NULL),
        (SELECT count(*) FROM follows f
           JOIN profiles p ON p.id = f.follower_profile_id
           JOIN accounts a ON a.id = p.account_id
          WHERE a.uid = p_uid AND p.deleted_at IS NULL);
$$;

REVOKE ALL ON FUNCTION user_follow_stats(BIGINT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION user_follow_stats(BIGINT) TO hili_app;
