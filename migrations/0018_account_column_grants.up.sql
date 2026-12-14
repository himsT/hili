-- Runtime role may update user-editable columns, not identity or role fields.
REVOKE UPDATE ON accounts FROM hili_app;

GRANT UPDATE (
    username,
    password_hash,
    email,
    email_verified_at,
    disabled_at,
    token_version,
    apikey_hash,
    apikey2_hash,
    apikey_note,
    apikey2_note,
    apikey_created_at,
    apikey2_created_at,
    global_settings,
    location_city,
    location_updated_at,
    username_changed_at,
    updated_at,
    avatar_url,
    bio,
    space_settings
) ON accounts TO hili_app;
