ALTER TABLE accounts ADD COLUMN ip_location TEXT;
GRANT UPDATE (ip_location) ON accounts TO hili_app;
