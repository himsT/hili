CREATE TABLE watch_progress (
    profile_id       UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    video_id         BIGINT NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    position_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    duration_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (profile_id, video_id)
);

CREATE INDEX watch_progress_profile_time_idx
    ON watch_progress (profile_id, updated_at DESC);

ALTER TABLE watch_progress ENABLE ROW LEVEL SECURITY;
ALTER TABLE watch_progress FORCE ROW LEVEL SECURITY;
CREATE POLICY watch_progress_owner ON watch_progress
    FOR ALL TO hili_app
    USING (profile_id = app_current_profile())
    WITH CHECK (profile_id = app_current_profile());

GRANT SELECT, INSERT, UPDATE, DELETE ON watch_progress TO hili_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON watch_progress TO hili_admin;
