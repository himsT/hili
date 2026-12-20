-- Fan groups let a space owner organize their followers. Follow rows are
-- owned by the follower profile under RLS, so membership is stored in a
-- separate table scoped to the owner profile and active-follow checks go
-- through narrow SECURITY DEFINER helpers.

CREATE TABLE fan_group_members (
    profile_id   UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    follower_uid BIGINT NOT NULL REFERENCES accounts(uid) ON DELETE CASCADE,
    group_id     BIGINT REFERENCES interaction_groups(id) ON DELETE SET NULL,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (profile_id, follower_uid)
);

CREATE INDEX fan_group_members_group_idx
    ON fan_group_members (profile_id, group_id);

ALTER TABLE fan_group_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE fan_group_members FORCE ROW LEVEL SECURITY;

CREATE POLICY fan_group_members_owner ON fan_group_members
    FOR ALL TO hili_app
    USING (profile_id = app_current_profile())
    WITH CHECK (profile_id = app_current_profile());

GRANT SELECT, INSERT, UPDATE, DELETE ON fan_group_members TO hili_app;

CREATE OR REPLACE FUNCTION profile_has_follower(p_profile_id UUID, p_follower_uid BIGINT)
RETURNS BOOLEAN
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM profiles p
        JOIN accounts target ON target.id = p.account_id
        JOIN follows f ON f.target_uid = target.uid
        JOIN profiles fp ON fp.id = f.follower_profile_id AND fp.deleted_at IS NULL
        JOIN accounts follower ON follower.id = fp.account_id
        WHERE p.id = p_profile_id
          AND p.deleted_at IS NULL
          AND p_profile_id = app_current_profile()
          AND target.disabled_at IS NULL
          AND follower.uid = p_follower_uid
          AND follower.disabled_at IS NULL
    );
$$;

CREATE OR REPLACE FUNCTION fan_group_member_count(p_group_id BIGINT)
RETURNS BIGINT
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT count(*)
    FROM fan_group_members m
    JOIN interaction_groups g
      ON g.id = m.group_id AND g.profile_id = m.profile_id AND g.group_type = 'fan'
    JOIN profiles tp ON tp.id = g.profile_id AND tp.deleted_at IS NULL
    JOIN accounts target ON target.id = tp.account_id AND target.disabled_at IS NULL
    JOIN accounts follower ON follower.uid = m.follower_uid AND follower.disabled_at IS NULL
    WHERE m.group_id = p_group_id
      AND g.profile_id = app_current_profile()
      AND EXISTS (
          SELECT 1
          FROM follows f
          JOIN profiles fp ON fp.id = f.follower_profile_id AND fp.deleted_at IS NULL
          JOIN accounts fa ON fa.id = fp.account_id
          WHERE f.target_uid = target.uid
            AND fa.uid = m.follower_uid
      );
$$;

CREATE OR REPLACE FUNCTION fan_group_assignments_current()
RETURNS TABLE (uid BIGINT, group_id BIGINT)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT m.follower_uid, m.group_id
    FROM fan_group_members m
    JOIN interaction_groups g
      ON g.id = m.group_id AND g.profile_id = m.profile_id AND g.group_type = 'fan'
    JOIN profiles p ON p.id = m.profile_id AND p.deleted_at IS NULL
    JOIN accounts target ON target.id = p.account_id AND target.disabled_at IS NULL
    JOIN accounts follower ON follower.uid = m.follower_uid AND follower.disabled_at IS NULL
    WHERE m.profile_id = app_current_profile()
      AND m.group_id IS NOT NULL
      AND EXISTS (
          SELECT 1
          FROM follows f
          JOIN profiles fp ON fp.id = f.follower_profile_id AND fp.deleted_at IS NULL
          JOIN accounts fa ON fa.id = fp.account_id
          WHERE f.target_uid = target.uid
            AND fa.uid = m.follower_uid
      )
    ORDER BY m.follower_uid ASC;
$$;

REVOKE ALL ON FUNCTION profile_has_follower(UUID, BIGINT) FROM PUBLIC;
REVOKE ALL ON FUNCTION fan_group_member_count(BIGINT) FROM PUBLIC;
REVOKE ALL ON FUNCTION fan_group_assignments_current() FROM PUBLIC;

GRANT EXECUTE ON FUNCTION profile_has_follower(UUID, BIGINT) TO hili_app;
GRANT EXECUTE ON FUNCTION fan_group_member_count(BIGINT) TO hili_app;
GRANT EXECUTE ON FUNCTION fan_group_assignments_current() TO hili_app;
