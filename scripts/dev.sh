#!/usr/bin/env bash
# Startet Manduo ohne opngw für lokale Entwicklung und Tests.
set -euo pipefail
cd "$(dirname "$0")/.."

api_port=${MANDUO_DEV_API_PORT:-8089}
postgres_port=${MANDUO_DEV_POSTGRES_PORT:-54329}
if lsof -iTCP:"$api_port" -sTCP:LISTEN -nP >/dev/null 2>&1; then
  echo "API-Port $api_port ist belegt. Setze MANDUO_DEV_API_PORT auf einen freien Port." >&2
  exit 1
fi

export MANDUO_AUTH=dev MANDUO_ENV=development
export MANDUO_LISTEN="127.0.0.1:$api_port"
export MANDUO_OWNER_DATABASE_URL="postgres://postgres:postgres@127.0.0.1:$postgres_port/manduo"
export MANDUO_DATABASE_URL="postgres://manduo_app:manduo_app@127.0.0.1:$postgres_port/manduo"
export MANDUO_API_URL="http://$MANDUO_LISTEN"
export MANDUO_PUBLIC_API_URL="$MANDUO_API_URL" MANDUO_BASE_HOST=localhost
unset MANDUO_OPNGW_CONTROL_URL MANDUO_OPNGW_TENANT_ID MANDUO_OPNGW_MANAGEMENT_TOKEN
unset S3_BUCKET MANDUO_PRINT_GRPC_LISTEN

docker compose up -d --wait
(cd api && go build -tags manduodev -ldflags="-s -w" -o ../bin/manduo ./cmd/manduo)
bin/manduo migrate
docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 -U postgres -d manduo < api/dev/seed.sql
[ -f web/.env.local ] || cp web/.env.example web/.env.local
rm -rf web/.next/dev/cache web/.next/cache
export NEXT_TELEMETRY_DISABLED=1
(cd web && pnpm install --frozen-lockfile)

port=3000
while lsof -iTCP:"$port" -sTCP:LISTEN -nP >/dev/null 2>&1; do port=$((port + 1)); done
export MANDUO_DOWNLOAD_ORIGIN="http://cdn.localhost:$port"

# Schlüssel für gespeicherte Zugangsdaten. Geht er verloren, müssen Integrationen neu verbunden werden.
mkdir -p .dev
[ -f .dev/secret-key ] || (umask 077 && openssl rand -base64 32 > .dev/secret-key)
MANDUO_SECRET_KEY="$(cat .dev/secret-key)"
export MANDUO_SECRET_KEY

pids=()
cleanup() {
  if (( ${#pids[@]} )); then
    kill "${pids[@]}" 2>/dev/null || true
    wait "${pids[@]}" 2>/dev/null || true
  fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

MANDUO_METRICS_LISTEN="${MANDUO_API_METRICS_LISTEN-127.0.0.1:9091}" bin/manduo serve &
pids+=("$!")
MANDUO_METRICS_LISTEN="${MANDUO_WORKER_METRICS_LISTEN-127.0.0.1:9092}" bin/manduo worker &
pids+=("$!")
echo "Manduo Standalone: http://localhost:$port (Portal: http://benouarets.localhost:$port)"
(cd web && exec node node_modules/next/dist/bin/next dev --hostname localhost --port "$port") &
pids+=("$!")

while true; do
  for pid in "${pids[@]}"; do
    if ! kill -0 "$pid" 2>/dev/null; then
      wait "$pid"
      exit 0
    fi
  done
  sleep 1
done
