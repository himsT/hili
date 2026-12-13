-- Resolve a comment's account for notifications.
--
-- The caller is usually a different account. profiles has RLS, so joining it
-- directly from the actor's scope hides the parent comment author. This small
-- definer function only returns the account id.
CREATE OR REPLACE FUNCTION comment_author_account(p_comment_id BIGINT)
RETURNS BIGINT
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT a.id
    FROM profile_comments c
    JOIN profiles p ON p.id = c.profile_id
    JOIN accounts a ON a.id = p.account_id
    WHERE c.id = p_comment_id AND c.deleted_at IS NULL;
$$;

REVOKE ALL ON FUNCTION comment_author_account(BIGINT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION comment_author_account(BIGINT) TO hili_app;
