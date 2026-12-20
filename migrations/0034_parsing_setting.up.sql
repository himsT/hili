INSERT INTO site_settings (key, value, updated_at)
VALUES ('parsing_enabled', 'true'::jsonb, now())
ON CONFLICT (key) DO NOTHING;
