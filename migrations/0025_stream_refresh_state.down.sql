ALTER TABLE video_streams
    DROP COLUMN IF EXISTS blocked_window_start,
    DROP COLUMN IF EXISTS blocked_window_count;
