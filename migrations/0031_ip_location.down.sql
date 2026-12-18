REVOKE UPDATE (ip_location) ON accounts FROM hili_app;
ALTER TABLE accounts DROP COLUMN IF EXISTS ip_location;
