CREATE TABLE reports (
    id                  BIGSERIAL PRIMARY KEY,
    reporter_account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    target_type         TEXT NOT NULL CHECK (target_type IN ('video', 'comment', 'user')),
    target_id           BIGINT NOT NULL,
    reason              TEXT NOT NULL,
    status              TEXT NOT NULL DEFAULT 'open'
                        CHECK (status IN ('open', 'resolved', 'dismissed')),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    handled_at          TIMESTAMPTZ,
    handled_by          BIGINT REFERENCES accounts(id) ON DELETE SET NULL
);

CREATE INDEX reports_status_time_idx ON reports (status, created_at DESC);
CREATE UNIQUE INDEX reports_open_unique
    ON reports (reporter_account_id, target_type, target_id)
    WHERE status = 'open';

ALTER TABLE reports ENABLE ROW LEVEL SECURITY;
ALTER TABLE reports FORCE ROW LEVEL SECURITY;
CREATE POLICY reports_insert ON reports
    FOR INSERT TO hili_app
    WITH CHECK (reporter_account_id = app_current_account());
CREATE POLICY reports_read_own ON reports
    FOR SELECT TO hili_app
    USING (reporter_account_id = app_current_account());

GRANT SELECT, INSERT ON reports TO hili_app;
GRANT USAGE, SELECT ON SEQUENCE reports_id_seq TO hili_app;
