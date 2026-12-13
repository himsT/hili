-- Daily stats for one video, readable by the uploader through the app.
--
-- The series is generated for every day in the range so the chart does not
-- have gaps. Counts only; no profile identities leave this function.

CREATE OR REPLACE FUNCTION video_stats_series(p_video_id BIGINT, p_days INT)
RETURNS TABLE (
    day DATE,
    views BIGINT,
    likes BIGINT,
    comments BIGINT,
    favorites BIGINT,
    coins BIGINT,
    shares BIGINT
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    WITH span AS (
        SELECT generate_series(
            current_date - (greatest(1, least(p_days, 90)) - 1),
            current_date,
            interval '1 day'
        )::date AS day
    ), events AS (
        SELECT date_trunc('day', created_at)::date AS day,
               count(*) FILTER (WHERE event_type = 'watch') AS views,
               count(*) FILTER (WHERE event_type = 'like') AS likes,
               count(*) FILTER (WHERE event_type = 'favorite') AS favorites,
               count(*) FILTER (WHERE event_type = 'coin') AS coins,
               count(*) FILTER (WHERE event_type = 'share') AS shares
        FROM profile_events
        WHERE video_id = p_video_id
        GROUP BY 1
    ), comments AS (
        SELECT date_trunc('day', created_at)::date AS day, count(*) AS comments
        FROM profile_comments
        WHERE video_id = p_video_id AND deleted_at IS NULL
        GROUP BY 1
    )
    SELECT s.day,
           coalesce(e.views, 0),
           coalesce(e.likes, 0),
           coalesce(c.comments, 0),
           coalesce(e.favorites, 0),
           coalesce(e.coins, 0),
           coalesce(e.shares, 0)
    FROM span s
    LEFT JOIN events e ON e.day = s.day
    LEFT JOIN comments c ON c.day = s.day
    ORDER BY s.day;
$$;

REVOKE ALL ON FUNCTION video_stats_series(BIGINT, INT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION video_stats_series(BIGINT, INT) TO hili_app;
