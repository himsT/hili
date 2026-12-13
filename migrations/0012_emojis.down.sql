DROP POLICY IF EXISTS emojis_read ON emojis;
DROP POLICY IF EXISTS emojis_write ON emojis;
DROP INDEX IF EXISTS emojis_owner_name_key;
ALTER TABLE emojis DISABLE ROW LEVEL SECURITY;
