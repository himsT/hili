-- Public comment listing needs the commenter name. profiles is account-scoped
-- under RLS, so a normal join would return nothing for visitors. This definer
-- function exposes only the fields a comment list needs.
CREATE OR REPLACE FUNCTION video_comments_public(
    p_video_id BIGINT,
    p_limit INT,
    p_offset INT
)
RETURNS TABLE (
    id BIGINT,
    parent_id BIGINT,
    content TEXT,
    author_uid BIGINT,
    author_name TEXT,
    is_mine BOOLEAN,
    created_at TIMESTAMPTZ
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT c.id, c.parent_id, c.content, a.uid, a.username,
           coalesce(c.profile_id = app_current_profile(), false),
           c.created_at
    FROM profile_comments c
    JOIN profiles p ON p.id = c.profile_id
    JOIN accounts a ON a.id = p.account_id
    WHERE c.video_id = p_video_id AND c.deleted_at IS NULL
    ORDER BY c.created_at DESC
    LIMIT greatest(1, least(p_limit, 100)) OFFSET greatest(0, p_offset);
$$;

REVOKE ALL ON FUNCTION video_comments_public(BIGINT, INT, INT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION video_comments_public(BIGINT, INT, INT) TO hili_app;
