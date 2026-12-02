#!/usr/bin/env bash
# Starts Manduo against the running local opngw gateway and directory.
set -euo pipefail
cd "$(dirname "$0")/.."

set -a
# shellcheck source=/dev/null
source "${MANDUO_OIDC_ENV_FILE:-$HOME/.config/opngw/manduo-dev.env}"
# shellcheck source=/dev/null
source "${MANDUO_GATEWAY_ENV_FILE:-$HOME/.config/opngw/manduo-gateway/manduo-gateway.env}"
export MANDUO_AUTH=opngw MANDUO_ENV=development
MANDUO_LISTEN=${MANDUO_LISTEN:-127.0.0.1:8089}
MANDUO_OWNER_DATABASE_URL=${MANDUO_OWNER_DATABASE_URL:-postgres://postgres:postgres@127.0.0.1:54329/manduo}
MANDUO_DATABASE_URL=${MANDUO_DATABASE_URL:-postgres://manduo_app:manduo_app@127.0.0.1:54329/manduo}
MANDUO_WEB_DATABASE_URL=${MANDUO_WEB_DATABASE_URL:-$MANDUO_DATABASE_URL}
MANDUO_TENANT=${MANDUO_TENANT:-00000000-0000-7000-8000-000000000001}
set +a
port=${APP_ORIGIN##*:}
if [[ ! "$port" =~ ^[0-9]+$ ]]; then
  echo "APP_ORIGIN must specify the registered local callback port." >&2
  exit 1
fi
export MANDUO_DOWNLOAD_ORIGIN="${MANDUO_DOWNLOAD_ORIGIN:-http://cdn.localhost:$port}"

export NEXT_TELEMETRY_DISABLED=1
docker compose up -d --wait
mkdir -p bin .dev
[ -f .dev/secret-key ] || (umask 077 && openssl rand -base64 32 > .dev/secret-key)
export MANDUO_SECRET_KEY
MANDUO_SECRET_KEY="$(cat .dev/secret-key)"
(cd api && go build -tags manduodev -ldflags="-s -w" -o ../bin/manduo ./cmd/manduo)
bin/manduo migrate
rm -rf web/.next/dev/cache web/.next/cache
(cd web && pnpm install --frozen-lockfile)

MANDUO_METRICS_LISTEN="${MANDUO_API_METRICS_LISTEN-127.0.0.1:9091}" bin/manduo serve &
api_pid=$!
MANDUO_METRICS_LISTEN="${MANDUO_WORKER_METRICS_LISTEN-127.0.0.1:9092}" bin/manduo worker &
worker_pid=$!
trap 'kill "$api_pid" "$worker_pid" 2>/dev/null || true' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
(cd web && pnpm dev --port "$port")
