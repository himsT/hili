DELETE FROM video_streams WHERE manifest_mode = 'hls';
ALTER TABLE video_streams DROP CONSTRAINT video_streams_manifest_mode_check;
ALTER TABLE video_streams ADD CONSTRAINT video_streams_manifest_mode_check
    CHECK (manifest_mode IN ('dash', 'direct'));
