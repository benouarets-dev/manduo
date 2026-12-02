#!/usr/bin/env bash
# Entfernt lokale Build-Caches, temporäre Test-Datenbanken und alte Hilfs-Binaries.
# Behält .dev/secret-key, Datenbank-Backups und die Entwicklungsdatenbanken (manduo, manduo_e2e).
# Mit --all wird zusätzlich der globale Go-Build-Cache geleert.
set -euo pipefail
cd "$(dirname "$0")/.."

rm -rf web/.next web/tsconfig.tsbuildinfo bin/manduo-test
if [ -d .dev ]; then
  # Nur alte ausführbare Hilfs-Binaries entfernen; secret-key und DB-Backups (0600) bleiben erhalten.
  find .dev -maxdepth 1 -type f -perm +111 -name 'manduo-*' -delete
fi

if docker compose ps --status running --services 2>/dev/null | grep -qx postgres; then
  docker compose exec -T postgres psql -U postgres -tAc "
    SELECT datname FROM pg_database
    WHERE datname LIKE 'test_%' OR datname LIKE 'manduo_test_tpl_%';
  " | while IFS= read -r db; do
    [ -n "$db" ] || continue
    docker compose exec -T postgres psql -U postgres -c "DROP DATABASE IF EXISTS \"$db\" WITH (FORCE);" >/dev/null
  done
fi

go clean -testcache
if [[ "${1:-}" == "--all" ]]; then
  go clean -cache
fi

echo "Bereinigt. Aktueller Platzbedarf im Projekt:"
du -sh . web/.next web/node_modules bin .dev 2>/dev/null || true
