DROP FUNCTION IF EXISTS video_local_stats(BIGINT);
ALTER TABLE videos DROP COLUMN IF EXISTS duration_seconds;
ALTER TABLE video_streams DROP COLUMN IF EXISTS height;
ALTER TABLE video_streams DROP COLUMN IF EXISTS width;
ALTER TABLE video_streams DROP COLUMN IF EXISTS bandwidth;
