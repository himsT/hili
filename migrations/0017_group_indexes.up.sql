CREATE INDEX IF NOT EXISTS profile_events_group_idx
    ON profile_events (group_id)
    WHERE group_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS follows_group_idx
    ON follows (group_id)
    WHERE group_id IS NOT NULL;
