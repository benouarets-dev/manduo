#!/usr/bin/env bash
# Startet Datenbank, API und Web für die lokale Entwicklung.
set -euo pipefail
cd "$(dirname "$0")/.."

docker compose up -d --wait
(cd api && go build -tags manduodev -ldflags="-s -w" -o ../bin/manduo ./cmd/manduo)
MANDUO_OWNER_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:54329/manduo' bin/manduo migrate
docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 -U postgres -d manduo < api/dev/seed.sql
[ -f web/.env.local ] || cp web/.env.example web/.env.local
rm -rf web/.next/dev/cache web/.next/cache
export NEXT_TELEMETRY_DISABLED=1

# Next.js erkennt Dienste auf *:PORT nicht, wenn es selbst an localhost bindet.
port=3000
while lsof -iTCP:"$port" -sTCP:LISTEN -nP >/dev/null 2>&1; do port=$((port + 1)); done

# Schlüssel für gespeicherte Zugangsdaten. Geht er verloren, müssen Integrationen neu verbunden werden.
mkdir -p .dev
[ -f .dev/secret-key ] || (umask 077 && openssl rand -base64 32 > .dev/secret-key)
MANDUO_SECRET_KEY="$(cat .dev/secret-key)"
export MANDUO_SECRET_KEY
export MANDUO_DATABASE_URL='postgres://manduo_app:manduo_app@127.0.0.1:54329/manduo'

trap 'kill 0' EXIT
MANDUO_METRICS_LISTEN="${MANDUO_API_METRICS_LISTEN-127.0.0.1:9091}" MANDUO_ENV=development MANDUO_AUTH=dev bin/manduo serve &
MANDUO_METRICS_LISTEN="${MANDUO_WORKER_METRICS_LISTEN-127.0.0.1:9092}" MANDUO_ENV=development bin/manduo worker &
(cd web && pnpm install --frozen-lockfile && MANDUO_AUTH=dev MANDUO_DOWNLOAD_ORIGIN="${MANDUO_DOWNLOAD_ORIGIN:-http://cdn.localhost:$port}" pnpm dev --port "$port") &
wait
