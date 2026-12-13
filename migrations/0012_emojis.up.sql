-- Emoji packs: public emojis plus each profile's private ones.
--
-- The table existed from the first migration without RLS. Reads allow public
-- rows and the viewer's own rows; writes only touch the viewer's own rows.

ALTER TABLE emojis ENABLE ROW LEVEL SECURITY;
ALTER TABLE emojis FORCE ROW LEVEL SECURITY;

CREATE POLICY emojis_read ON emojis
    FOR SELECT TO hili_app
    USING (is_public OR uploader_profile_id = app_current_profile());

CREATE POLICY emojis_write ON emojis
    FOR ALL TO hili_app
    USING (uploader_profile_id = app_current_profile())
    WITH CHECK (uploader_profile_id = app_current_profile());

GRANT SELECT, INSERT, UPDATE, DELETE ON emojis TO hili_app;

CREATE UNIQUE INDEX emojis_owner_name_key
    ON emojis (uploader_profile_id, lower(name))
    WHERE uploader_profile_id IS NOT NULL;
