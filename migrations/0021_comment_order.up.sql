-- Offset pagination needs a total order. created_at alone can tie when several
-- comments land in the same transaction or clock tick, which lets a row show up
-- on two pages. Use the primary key as the final tie-breaker.
CREATE OR REPLACE FUNCTION video_comments_page(
    p_video_id BIGINT,
    p_users TEXT[],
    p_keywords TEXT[],
    p_sort TEXT,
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
    total BIGINT,
    likes BIGINT,
    liked BOOLEAN
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    WITH visible AS (
        SELECT c.id, c.parent_id, c.content, c.profile_id, c.created_at,
               a.uid, a.username
        FROM profile_comments c
        JOIN profiles p ON p.id = c.profile_id
        JOIN accounts a ON a.id = p.account_id
        WHERE c.video_id = p_video_id AND c.deleted_at IS NULL
          AND (cardinality(p_users) = 0 OR NOT (lower(a.username) = ANY(p_users)))
          AND (cardinality(p_keywords) = 0 OR NOT EXISTS (
              SELECT 1 FROM unnest(p_keywords) kw
              WHERE position(kw in lower(c.content)) > 0
          ))
    )
    SELECT v.id, v.parent_id, v.content, v.uid, v.username,
           coalesce(v.profile_id = app_current_profile(), false),
           v.created_at,
           (SELECT count(*) FROM visible),
           (SELECT count(*) FROM comment_likes cl WHERE cl.comment_id = v.id),
           EXISTS (
               SELECT 1 FROM comment_likes cl
               WHERE cl.comment_id = v.id AND cl.profile_id = app_current_profile()
           )
    FROM visible v
    WHERE v.parent_id IS NULL
    ORDER BY
      CASE WHEN p_sort = 'hot' THEN (
          SELECT count(*) FROM comment_likes cl WHERE cl.comment_id = v.id
      ) ELSE 0 END DESC,
      v.created_at DESC,
      v.id DESC
    LIMIT greatest(1, least(p_limit, 100)) OFFSET greatest(0, p_offset);
$$;
