-- One-time email verification and password reset tokens. Only the SHA-256
-- hash is stored; the raw token is sent by mail and never persisted.
CREATE TABLE account_tokens (
    id          BIGSERIAL PRIMARY KEY,
    account_id  BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    purpose     TEXT NOT NULL CHECK (purpose IN ('verify_email', 'reset_password')),
    token_hash  BYTEA NOT NULL UNIQUE,
    email       TEXT,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX account_tokens_account_idx
    ON account_tokens (account_id, purpose, created_at DESC);

GRANT SELECT, INSERT, UPDATE, DELETE ON account_tokens TO hili_app;
GRANT USAGE, SELECT ON SEQUENCE account_tokens_id_seq TO hili_app;
