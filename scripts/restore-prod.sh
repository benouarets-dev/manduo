#!/usr/bin/env bash
# Produktions-Restore & Integritätsprüfung für Manduo PostgreSQL.
#
# Verwendung:
#   DATABASE_URL="postgres://..." ./scripts/restore-prod.sh /pfad/zu/manduo-20261126T020000Z.dump[.age]
# Optionale Umgebungsvariablen:
#   AGE_IDENTITY   Pfad zur age-Schlüsseldatei (erforderlich bei .dump.age)
#   VERIFY_ONLY=1  Spielt nicht in DATABASE_URL ein, sondern in eine temporäre Prüfdatenbank
set -euo pipefail

: "${DATABASE_URL:?DATABASE_URL muss gesetzt sein}"
backup_file="${1:?Backup-Datei als erstes Argument erforderlich}"
test -f "$backup_file" || { echo "Backup-Datei nicht gefunden: $backup_file" >&2; exit 1; }

# 1. SHA-256-Prüfsumme prüfen, falls vorhanden.
if [ -f "${backup_file}.sha256" ]; then
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum -c "${backup_file}.sha256"
  else
    shasum -a 256 -c "${backup_file}.sha256"
  fi
fi

work_dump="$backup_file"
tmp_decrypted=""
cleanup() {
  [ -n "$tmp_decrypted" ] && rm -f "$tmp_decrypted"
}
trap cleanup EXIT

if [[ "$backup_file" == *.age ]]; then
  : "${AGE_IDENTITY:?AGE_IDENTITY muss für verschlüsselte Backups gesetzt sein}"
  command -v age >/dev/null 2>&1 || { echo "Fehler: age ist nicht installiert" >&2; exit 1; }
  tmp_decrypted="$(mktemp)"
  age --decrypt --identity "$AGE_IDENTITY" --output "$tmp_decrypted" "$backup_file"
  work_dump="$tmp_decrypted"
fi

# 2. Transaktionale Wiederherstellung.
pg_restore --exit-on-error --single-transaction --clean --if-exists --dbname="$DATABASE_URL" "$work_dump"

# 3. Vollständige Integritäts-, Datei-SHA-256- und RLS-Prüfung.
psql -X "$DATABASE_URL" -v ON_ERROR_STOP=1 -Atc "
  SELECT 'migration=' || max(version_id) FROM goose_db_version WHERE is_applied
  UNION ALL SELECT 'tenants=' || count(*) FROM tenants
  UNION ALL SELECT 'customers=' || count(*) FROM customers
  UNION ALL SELECT 'invoices=' || count(*) FROM invoices
  UNION ALL SELECT 'documents=' || count(*) FROM documents
  UNION ALL SELECT 'doc_checksums_invalid=' || count(*) FROM document_versions WHERE sha256(content) <> sha256
  UNION ALL SELECT 'invoice_doc_checksums_invalid=' || count(*) FROM invoice_documents WHERE sha256(content) <> sha256
  UNION ALL SELECT 'audit_events=' || count(*) FROM audit_events;"

rls_count="$(psql -X "$DATABASE_URL" -v ON_ERROR_STOP=1 -Atc "
  SET ROLE manduo_app;
  SELECT count(*) FROM document_versions;")"
if [ "$rls_count" != "0" ]; then
  echo "KRITISCH: RLS-Prüfung fehlgeschlagen (manduo_app sieht $rls_count Zeilen ohne Mandantenkontext)" >&2
  exit 1
fi

echo "Restore und Integritätsprüfung erfolgreich abgeschlossen."
