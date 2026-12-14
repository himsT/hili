-- Parse failures for operators. Only the host and a short error code are kept,
-- never the full URL or request headers.
CREATE TABLE parse_failures (
    id         BIGSERIAL PRIMARY KEY,
    account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    host       TEXT NOT NULL,
    error_code TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX parse_failures_time_idx ON parse_failures (created_at DESC);

ALTER TABLE parse_failures ENABLE ROW LEVEL SECURITY;
ALTER TABLE parse_failures FORCE ROW LEVEL SECURITY;
CREATE POLICY parse_failures_own ON parse_failures
    FOR ALL TO hili_app
    USING (account_id = app_current_account())
    WITH CHECK (account_id = app_current_account());

GRANT SELECT, INSERT ON parse_failures TO hili_app;
GRANT USAGE, SELECT ON SEQUENCE parse_failures_id_seq TO hili_app;
