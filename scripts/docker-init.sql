-- Development only. Change these passwords anywhere real.
CREATE ROLE hili_app LOGIN PASSWORD 'dev-app-password';
CREATE ROLE hili_admin LOGIN BYPASSRLS PASSWORD 'dev-admin-password';
CREATE DATABASE hili OWNER hili_admin;
