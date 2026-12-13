ALTER TABLE videos ADD COLUMN duration_seconds DOUBLE PRECISION;
ALTER TABLE video_streams ADD COLUMN height INT;
ALTER TABLE video_streams ADD COLUMN width INT;
ALTER TABLE video_streams ADD COLUMN bandwidth BIGINT;

-- Public page needs aggregate counts without exposing individual profile_events
-- rows. The function runs as its owner (hili_admin, BYPASSRLS) and returns only
-- totals. Do not grant SELECT on profile_events to make the counts work.
CREATE OR REPLACE FUNCTION video_local_stats(p_video_id BIGINT)
RETURNS TABLE (
    likes     BIGINT,
    comments  BIGINT,
    favorites BIGINT,
    coins     BIGINT,
    shares    BIGINT,
    views     BIGINT
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT
        (SELECT count(*) FROM profile_events
          WHERE video_id = p_video_id AND event_type = 'like'),
        (SELECT count(*) FROM profile_comments
          WHERE video_id = p_video_id AND deleted_at IS NULL),
        (SELECT count(*) FROM profile_events
          WHERE video_id = p_video_id AND event_type = 'favorite'),
        (SELECT count(*) FROM profile_events
          WHERE video_id = p_video_id AND event_type = 'coin'),
        (SELECT count(*) FROM profile_events
          WHERE video_id = p_video_id AND event_type = 'share'),
        (SELECT count(*) FROM profile_events
          WHERE video_id = p_video_id AND event_type = 'watch');
$$;

REVOKE ALL ON FUNCTION video_local_stats(BIGINT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION video_local_stats(BIGINT) TO hili_app;
