CREATE TABLE conversations (
    id         BIGSERIAL PRIMARY KEY,
    account_a  BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    account_b  BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (account_a < account_b),
    UNIQUE (account_a, account_b)
);

CREATE INDEX conversations_recent_idx ON conversations (updated_at DESC);

CREATE TABLE direct_messages (
    id                  BIGSERIAL PRIMARY KEY,
    conversation_id     BIGINT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    sender_account_id   BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    recipient_account_id BIGINT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    body                TEXT NOT NULL,
    read_at             TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX direct_messages_thread_idx ON direct_messages (conversation_id, created_at DESC);
CREATE INDEX direct_messages_unread_idx ON direct_messages (recipient_account_id, read_at) WHERE read_at IS NULL;

ALTER TABLE conversations ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversations FORCE ROW LEVEL SECURITY;
CREATE POLICY conversations_participant ON conversations
    FOR ALL TO hili_app
    USING (account_a = app_current_account() OR account_b = app_current_account())
    WITH CHECK (account_a = app_current_account() OR account_b = app_current_account());

ALTER TABLE direct_messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE direct_messages FORCE ROW LEVEL SECURITY;
CREATE POLICY direct_messages_participant ON direct_messages
    FOR ALL TO hili_app
    USING (sender_account_id = app_current_account() OR recipient_account_id = app_current_account())
    WITH CHECK (sender_account_id = app_current_account() OR recipient_account_id = app_current_account());

GRANT SELECT, INSERT, UPDATE, DELETE ON conversations, direct_messages TO hili_app;
GRANT USAGE, SELECT ON SEQUENCE conversations_id_seq, direct_messages_id_seq TO hili_app;

ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check
    CHECK (kind IN ('reply', 'comment', 'follow', 'like', 'trigger', 'publish', 'message'));
