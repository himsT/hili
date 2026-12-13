-- Comment threads and likes.
--
-- comment_likes is RLS-scoped to the viewer, so counts and "liked by me" need
-- definer functions. Thread pages only paginate top-level comments; replies are
-- fetched for the parents on the current page.

CREATE TABLE comment_likes (
    profile_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    comment_id BIGINT NOT NULL REFERENCES profile_comments(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (profile_id, comment_id)
);
CREATE INDEX comment_likes_comment_idx ON comment_likes (comment_id);

ALTER TABLE comment_likes ENABLE ROW LEVEL SECURITY;
ALTER TABLE comment_likes FORCE ROW LEVEL SECURITY;
CREATE POLICY comment_likes_own ON comment_likes
    FOR ALL TO hili_app
    USING (profile_id = app_current_profile())
    WITH CHECK (profile_id = app_current_profile());

GRANT SELECT, INSERT, DELETE ON comment_likes TO hili_app;

CREATE OR REPLACE FUNCTION comment_like_count(p_comment_id BIGINT)
RETURNS BIGINT
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT count(*) FROM comment_likes WHERE comment_id = p_comment_id;
$$;

REVOKE ALL ON FUNCTION comment_like_count(BIGINT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION comment_like_count(BIGINT) TO hili_app;

DROP FUNCTION IF EXISTS video_comments_visible(BIGINT, TEXT[], TEXT[], INT, INT);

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
      v.created_at DESC
    LIMIT greatest(1, least(p_limit, 100)) OFFSET greatest(0, p_offset);
$$;

CREATE OR REPLACE FUNCTION video_comment_replies(
    p_parent_ids BIGINT[],
    p_users TEXT[],
    p_keywords TEXT[]
)
RETURNS TABLE (
    id BIGINT,
    parent_id BIGINT,
    content TEXT,
    author_uid BIGINT,
    author_name TEXT,
    is_mine BOOLEAN,
    created_at TIMESTAMPTZ,
    likes BIGINT,
    liked BOOLEAN
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT c.id, c.parent_id, c.content, a.uid, a.username,
           coalesce(c.profile_id = app_current_profile(), false),
           c.created_at,
           (SELECT count(*) FROM comment_likes cl WHERE cl.comment_id = c.id),
           EXISTS (
               SELECT 1 FROM comment_likes cl
               WHERE cl.comment_id = c.id AND cl.profile_id = app_current_profile()
           )
    FROM profile_comments c
    JOIN profiles p ON p.id = c.profile_id
    JOIN accounts a ON a.id = p.account_id
    WHERE c.parent_id = ANY(p_parent_ids) AND c.deleted_at IS NULL
      AND (cardinality(p_users) = 0 OR NOT (lower(a.username) = ANY(p_users)))
      AND (cardinality(p_keywords) = 0 OR NOT EXISTS (
          SELECT 1 FROM unnest(p_keywords) kw
          WHERE position(kw in lower(c.content)) > 0
      ))
    ORDER BY c.created_at ASC
    LIMIT 500;
$$;

REVOKE ALL ON FUNCTION video_comments_page(BIGINT, TEXT[], TEXT[], TEXT, INT, INT) FROM PUBLIC;
REVOKE ALL ON FUNCTION video_comment_replies(BIGINT[], TEXT[], TEXT[]) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION video_comments_page(BIGINT, TEXT[], TEXT[], TEXT, INT, INT) TO hili_app;
GRANT EXECUTE ON FUNCTION video_comment_replies(BIGINT[], TEXT[], TEXT[]) TO hili_app;
