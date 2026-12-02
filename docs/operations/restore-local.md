# PostgreSQL-Wiederherstellung im lokalen Teststack

Der Test sichert `manduo_e2e` aus dem laufenden Compose-Stack und spielt die Sicherung in eine neue Datenbank ein. Die Anwendung bleibt mit ihrer bisherigen Datenbank verbunden. Starte den Test im Repository-Stammverzeichnis und verwende eine Phase ohne Schreibzugriffe, damit beide Bestände direkt vergleichbar sind.

```bash
set -euo pipefail
mkdir -p .dev
backup=$(mktemp .dev/manduo-e2e-restore-check.XXXXXX)
restore_db="manduo_restore_check_$(date +%s)_$$"

docker compose exec -T postgres pg_dump -U postgres -Fc -d manduo_e2e > "$backup"
test -s "$backup"
docker compose exec -T postgres createdb -U postgres "$restore_db"
trap 'docker compose exec -T postgres dropdb -U postgres "$restore_db"' EXIT
docker compose exec -T postgres pg_restore -U postgres \
  --exit-on-error --single-transaction -d "$restore_db" < "$backup"

for db in manduo_e2e "$restore_db"; do
  printf '%s\n' "$db"
  docker compose exec -T postgres psql -X -U postgres -d "$db" \
    -v ON_ERROR_STOP=1 -Atc "
      SELECT 'migration=' || max(version_id) FROM goose_db_version WHERE is_applied
      UNION ALL SELECT 'tenants=' || count(*) FROM tenants
      UNION ALL SELECT 'documents=' || count(*) FROM documents
      UNION ALL SELECT 'versions=' || count(*) FROM document_versions
      UNION ALL SELECT 'checksums_invalid=' || count(*) FROM document_versions WHERE sha256(content) <> sha256
      UNION ALL SELECT 'audit_events=' || count(*) FROM audit_events;"
done

docker compose exec -T postgres psql -X -U postgres -d "$restore_db" \
  -v ON_ERROR_STOP=1 -Atc "
    SET ROLE manduo_app;
    SELECT 'RLS_without_tenant=' || count(*) FROM document_versions;"
printf 'Backup: %s\n' "$backup"
```

Die Migrationsnummer und die Anzahlen sollen übereinstimmen. `checksums_invalid` und `RLS_without_tenant` müssen jeweils null sein. Der Test entfernt die temporäre Datenbank und belässt die Sicherung unter `.dev`.

Für eine Wiederherstellung auf einem anderen PostgreSQL-Server müssen die Anwendungsrollen vorhanden sein. Für einen vollständigen Neustart der Anwendung sind außerdem die getrennt hinterlegten Schlüssel für verschlüsselte Integrationsdaten und Sitzungen nötig.
