-- Track 403/410 failures in a short window so a stream is refreshed only after
-- two blocks within five minutes, and at most once every twenty minutes.
ALTER TABLE video_streams
    ADD COLUMN blocked_window_start TIMESTAMPTZ,
    ADD COLUMN blocked_window_count INTEGER NOT NULL DEFAULT 0;
