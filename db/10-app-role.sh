#!/bin/sh
# Anwendungsrolle ohne Eigentum an Tabellen und ohne BYPASSRLS (wie api/dev/init.sql), mit dem
# Passwort aus MANDUO_APP_PASSWORD. Läuft nur beim ersten Start mit leerem Datenverzeichnis.
set -eu
: "${MANDUO_APP_PASSWORD:?MANDUO_APP_PASSWORD is required}"
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  -v password="$MANDUO_APP_PASSWORD" <<'SQL'
CREATE ROLE manduo_app LOGIN PASSWORD :'password' NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE;
SQL
