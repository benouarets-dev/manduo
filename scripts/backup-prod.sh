#!/usr/bin/env bash
# Produktions-Backup für Manduo PostgreSQL inkl. SHA-256-Prüfsumme, optionaler Verschlüsselung (age/gpg) und Aufbewahrungsrotation.
#
# Erforderliche Umgebungsvariablen:
#   DATABASE_URL          PostgreSQL-Verbindungs-URI mit Leserechten auf allen Tabellen (Owner-/Backup-Rolle)
#   BACKUP_DIR            Zielverzeichnis für Sicherungen (Standard: /var/backups/manduo)
# Optionale Umgebungsvariablen:
#   BACKUP_RETENTION_DAYS Anzahl Tage für lokale Rotation (Standard: 30)
#   AGE_RECIPIENT         age Public Key für verschlüsselte Backups (.dump.age)
set -euo pipefail

: "${DATABASE_URL:?DATABASE_URL muss gesetzt sein}"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/manduo}"
BACKUP_RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-30}"

umask 077
mkdir -p "$BACKUP_DIR"

timestamp="$(date -u +%Y%m%dT%H%M%SZ)"
tmp_dump="$(mktemp "$BACKUP_DIR/.manduo-${timestamp}.XXXXXX.dump")"
trap 'rm -f "$tmp_dump"' EXIT

# 1. Konsistenter Custom-Format-Dump (komprimiert, transaktional konsistent).
pg_dump --format=custom --compress=6 --no-owner --no-privileges --dbname="$DATABASE_URL" --file="$tmp_dump"
test -s "$tmp_dump"

# 2. Struktur-Prüfung über pg_restore --list (erkennt beschädigte Archive sofort).
pg_restore --list "$tmp_dump" >/dev/null

# 3. Optional verschlüsseln (age), sonst direkt finalisieren.
if [ -n "${AGE_RECIPIENT:-}" ]; then
  command -v age >/dev/null 2>&1 || { echo "Fehler: age ist nicht installiert" >&2; exit 1; }
  final_file="$BACKUP_DIR/manduo-${timestamp}.dump.age"
  age --recipient "$AGE_RECIPIENT" --output "$final_file" "$tmp_dump"
  rm -f "$tmp_dump"
else
  final_file="$BACKUP_DIR/manduo-${timestamp}.dump"
  mv "$tmp_dump" "$final_file"
fi

# 4. SHA-256-Prüfsumme neben dem Backup ablegen.
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum "$final_file" > "${final_file}.sha256"
else
  shasum -a 256 "$final_file" > "${final_file}.sha256"
fi

# 5. Alte lokale Sicherungen gemäß Aufbewahrungsfrist entfernen.
find "$BACKUP_DIR" -maxdepth 1 -type f \( -name 'manduo-*.dump' -o -name 'manduo-*.dump.age' -o -name 'manduo-*.sha256' \) \
  -mtime "+${BACKUP_RETENTION_DAYS}" -delete

printf 'Backup abgeschlossen: %s\n' "$final_file"
