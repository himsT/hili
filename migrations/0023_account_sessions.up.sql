-- Per-login sessions so a user can see active devices and revoke one without
-- waiting for the token to expire. token_version is copied at issue time and
-- invalidates every older session after a password change.
CREATE TABLE account_sessions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id    BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    token_version INTEGER NOT NULL,
    user_agent    TEXT NOT NULL DEFAULT '',
    ip_address    INET,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at    TIMESTAMPTZ
);

CREATE INDEX account_sessions_account_idx
    ON account_sessions (account_id, last_seen_at DESC);

ALTER TABLE account_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE account_sessions FORCE ROW LEVEL SECURITY;
CREATE POLICY account_sessions_own ON account_sessions
    FOR ALL TO hili_app
    USING (account_id = app_current_account())
    WITH CHECK (account_id = app_current_account());

GRANT SELECT, INSERT, UPDATE, DELETE ON account_sessions TO hili_app;

-- Auth middleware runs before any profile transaction, so session validation
-- lives in a definer function. It also refreshes last_seen at most once a
-- minute to avoid a write on every request.
CREATE OR REPLACE FUNCTION auth_session_valid(
    p_session UUID,
    p_account BIGINT,
    p_version INT
) RETURNS BOOLEAN
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    ok BOOLEAN;
BEGIN
    SELECT EXISTS (
        SELECT 1 FROM account_sessions
        WHERE id = p_session
          AND account_id = p_account
          AND token_version = p_version
          AND revoked_at IS NULL
    ) INTO ok;
    IF ok THEN
        UPDATE account_sessions SET last_seen_at = now()
        WHERE id = p_session AND last_seen_at < now() - interval '1 minute';
    END IF;
    RETURN ok;
END;
$$;

REVOKE ALL ON FUNCTION auth_session_valid(UUID, BIGINT, INT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_session_valid(UUID, BIGINT, INT) TO hili_app;
