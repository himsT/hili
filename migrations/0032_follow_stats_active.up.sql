CREATE OR REPLACE FUNCTION user_follow_stats(p_uid BIGINT)
RETURNS TABLE (followers BIGINT, following BIGINT)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT
        (SELECT count(*) FROM follows f
           JOIN profiles p ON p.id = f.follower_profile_id
           JOIN accounts fa ON fa.id = p.account_id
          WHERE f.target_uid = p_uid AND p.deleted_at IS NULL AND fa.disabled_at IS NULL),
        (SELECT count(*) FROM follows f
           JOIN profiles p ON p.id = f.follower_profile_id
           JOIN accounts a ON a.id = p.account_id
           JOIN accounts ta ON ta.uid = f.target_uid
          WHERE a.uid = p_uid AND p.deleted_at IS NULL AND ta.disabled_at IS NULL);
$$;

REVOKE ALL ON FUNCTION user_follow_stats(BIGINT) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION user_follow_stats(BIGINT) TO hili_app;
