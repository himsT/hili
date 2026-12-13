CREATE OR REPLACE FUNCTION user_following_public(
    p_uid BIGINT,
    p_limit INT,
    p_offset INT
)
RETURNS TABLE (
    uid BIGINT,
    username TEXT,
    avatar_url TEXT,
    bio TEXT,
    is_following BOOLEAN,
    followed_at TIMESTAMPTZ
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT a.uid, a.username, a.avatar_url, a.bio,
           coalesce(EXISTS (
               SELECT 1 FROM follows f2
               WHERE f2.target_uid = a.uid
                 AND f2.follower_profile_id = app_current_profile()
           ), false),
           f.created_at
    FROM follows f
    JOIN accounts a ON a.uid = f.target_uid
    JOIN profiles p ON p.id = f.follower_profile_id
    WHERE p.account_id = (SELECT id FROM accounts WHERE uid = p_uid)
      AND p.deleted_at IS NULL AND a.disabled_at IS NULL
    ORDER BY f.created_at DESC
    LIMIT greatest(1, least(p_limit, 100)) OFFSET greatest(0, p_offset);
$$;

CREATE OR REPLACE FUNCTION user_followers_public(
    p_uid BIGINT,
    p_limit INT,
    p_offset INT
)
RETURNS TABLE (
    uid BIGINT,
    username TEXT,
    avatar_url TEXT,
    bio TEXT,
    is_following BOOLEAN,
    followed_at TIMESTAMPTZ
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT a.uid, a.username, a.avatar_url, a.bio,
           coalesce(EXISTS (
               SELECT 1 FROM follows f2
               WHERE f2.target_uid = a.uid
                 AND f2.follower_profile_id = app_current_profile()
           ), false),
           f.created_at
    FROM follows f
    JOIN profiles p ON p.id = f.follower_profile_id
    JOIN accounts a ON a.id = p.account_id
    WHERE f.target_uid = p_uid
      AND p.deleted_at IS NULL AND a.disabled_at IS NULL
    ORDER BY f.created_at DESC
    LIMIT greatest(1, least(p_limit, 100)) OFFSET greatest(0, p_offset);
$$;

REVOKE ALL ON FUNCTION user_following_public(BIGINT, INT, INT) FROM PUBLIC;
REVOKE ALL ON FUNCTION user_followers_public(BIGINT, INT, INT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION user_following_public(BIGINT, INT, INT) TO hili_app;
GRANT EXECUTE ON FUNCTION user_followers_public(BIGINT, INT, INT) TO hili_app;
