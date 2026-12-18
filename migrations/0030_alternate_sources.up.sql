CREATE TABLE video_sources (
    id              BIGSERIAL PRIMARY KEY,
    video_id        BIGINT NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    source_platform TEXT NOT NULL,
    source_video_id TEXT NOT NULL,
    source_url      TEXT NOT NULL,
    source_data     JSONB NOT NULL DEFAULT '{}'::jsonb,
    fetch_status    TEXT NOT NULL DEFAULT 'ok',
    fetched_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (video_id, source_platform, source_video_id)
);
CREATE INDEX video_sources_video_idx ON video_sources (video_id);
GRANT SELECT, INSERT, UPDATE, DELETE ON video_sources TO hili_app;
GRANT USAGE, SELECT ON SEQUENCE video_sources_id_seq TO hili_app;
