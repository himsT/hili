#!/usr/bin/env bash
# Create the local database and the two roles hili expects.
# Safe to run twice: roles and the database are only created when missing.
set -euo pipefail

DB_NAME="${HILI_DB_NAME:-hili}"
APP_PASSWORD="${HILI_APP_PASSWORD:-dev-app-password}"
ADMIN_PASSWORD="${HILI_ADMIN_PASSWORD:-dev-admin-password}"

if ! id postgres >/dev/null 2>&1; then
  echo "postgres system user not found; install postgresql first" >&2
  exit 1
fi

run_psql() {
  runuser -u postgres -- psql -v ON_ERROR_STOP=1 -q -d postgres "$@"
}

run_psql <<SQL
DO \$\$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'hili_app') THEN
    CREATE ROLE hili_app LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'hili_admin') THEN
    CREATE ROLE hili_admin LOGIN BYPASSRLS;
  END IF;
END
\$\$;

ALTER ROLE hili_app WITH PASSWORD '${APP_PASSWORD}';
ALTER ROLE hili_admin WITH PASSWORD '${ADMIN_PASSWORD}';
SQL

if ! run_psql -tAc "SELECT 1 FROM pg_database WHERE datname = '${DB_NAME}'" | grep -q 1; then
  run_psql -c "CREATE DATABASE ${DB_NAME} OWNER hili_admin"
fi

echo "database ${DB_NAME} ready"
echo "  app   postgres://hili_app:${APP_PASSWORD}@127.0.0.1:5432/${DB_NAME}?sslmode=disable"
echo "  admin postgres://hili_admin:${ADMIN_PASSWORD}@127.0.0.1:5432/${DB_NAME}?sslmode=disable"
