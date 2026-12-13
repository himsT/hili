-- Comment listing with the viewer's blacklist applied.
--
-- profile_comments is read through a definer function because the join to
-- profiles would otherwise be filtered by RLS. The blacklist is passed as text
-- arrays: usernames are lowercased by the caller, keywords are matched with
-- position() so a keyword like "%" stays literal.
CREATE OR REPLACE FUNCTION video_comments_visible(
    p_video_id BIGINT,
    p_users TEXT[],
    p_keywords TEXT[],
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
    created_at TIMESTAMPTZ,
    total BIGINT
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT c.id, c.parent_id, c.content, a.uid, a.username,
           coalesce(c.profile_id = app_current_profile(), false),
           c.created_at,
           count(*) OVER ()
    FROM profile_comments c
    JOIN profiles p ON p.id = c.profile_id
    JOIN accounts a ON a.id = p.account_id
    WHERE c.video_id = p_video_id AND c.deleted_at IS NULL
      AND (cardinality(p_users) = 0 OR NOT (lower(a.username) = ANY(p_users)))
      AND (cardinality(p_keywords) = 0 OR NOT EXISTS (
          SELECT 1 FROM unnest(p_keywords) kw
          WHERE position(kw in lower(c.content)) > 0
      ))
    ORDER BY c.created_at DESC
    LIMIT greatest(1, least(p_limit, 100)) OFFSET greatest(0, p_offset);
$$;

REVOKE ALL ON FUNCTION video_comments_visible(BIGINT, TEXT[], TEXT[], INT, INT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION video_comments_visible(BIGINT, TEXT[], TEXT[], INT, INT) TO hili_app;
