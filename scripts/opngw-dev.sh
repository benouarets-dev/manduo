#!/usr/bin/env bash
set -euo pipefail

component=${1:?expected api, worker or web}
: "${OPNGW_DEV_OUT:?run this command through opngw dev}"
root="$(cd "$(dirname "$0")/.." && pwd)"
state="$(dirname "$(dirname "$OPNGW_DEV_OUT")")"
socket="$state/pg"
ready="$state/manduo-api-port"

export MANDUO_AUTH=dev MANDUO_ENV=development
export MANDUO_BASE_HOST=localhost
export MANDUO_MCP_ORIGIN="http://127.0.0.1:$OPNGW_DEV_PORT"
export MANDUO_MCP_CONSENT_ORIGIN="$MANDUO_MCP_ORIGIN"
unset S3_BUCKET MANDUO_OPNGW_CONTROL_URL MANDUO_OPNGW_TENANT_ID MANDUO_OPNGW_MANAGEMENT_TOKEN
unset MANDUO_PRINT_GRPC_LISTEN MANDUO_METRICS_LISTEN

wait_for_api() {
  for ((i = 0; i < 120; i++)); do
    if [[ -s "$ready" ]]; then
      api_port="$(cat "$ready")"
      if curl --silent --fail --max-time 1 -o /dev/null "http://127.0.0.1:$api_port/readyz"; then
        return
      fi
    fi
    sleep 1
  done
  echo "Manduo: Die lokale API ist nicht bereit. Siehe deren Ausgabe." >&2
  return 1
}

if [[ "$component" == web ]]; then
  export MANDUO_STRATA_DIST="${MANDUO_STRATA_DIST:-$root/../opngw-platform/opngw-strata/dist}"
  if [[ ! -f "$MANDUO_STRATA_DIST/bin.js" ]]; then
    echo "Strata fehlt. Setze MANDUO_STRATA_DIST auf das dist-Verzeichnis der gebauten CLI." >&2
    exit 1
  fi
  MANDUO_STRATA_DIST="$(cd "$MANDUO_STRATA_DIST" && pwd)"
  export NODE_ENV=development
  (cd "$root"; node "$MANDUO_STRATA_DIST/bin.js" migrate)
  export MANDUO_WEB_AUTH_SQLITE="$state/web-auth.sqlite"
  cd "$root/web"
  [[ -f node_modules/next/dist/bin/next ]] || pnpm install --frozen-lockfile
  wait_for_api
  export MANDUO_API_URL="http://127.0.0.1:$api_port"
  export MANDUO_PUBLIC_API_URL="$MANDUO_API_URL"
  export MANDUO_DEV_SUBJECT="${MANDUO_DEV_SUBJECT:-benouarets-admin}"
  export MANDUO_DEV_TENANT="${MANDUO_DEV_TENANT:-00000000-0000-7000-8000-000000000001}"
  export MANDUO_DOWNLOAD_ORIGIN="http://cdn.localhost:$OPNGW_DEV_PORT"
  export NEXT_TELEMETRY_DISABLED=1
  cat > "tsconfig.opngw-$OPNGW_DEV_PORT.json" <<EOF
{
  "extends": "./tsconfig.json",
  "include": [
    "next-env.d.ts",
    "**/*.ts",
    "**/*.tsx",
    "**/*.mts",
    ".next/opngw-$OPNGW_DEV_PORT/types/**/*.ts",
    ".next/opngw-$OPNGW_DEV_PORT/dev/types/**/*.ts"
  ]
}
EOF
  exec node node_modules/next/dist/bin/next dev --hostname 127.0.0.1 --port "$PORT"
fi

export PGHOST="$socket"
export MANDUO_OWNER_DATABASE_URL='postgres:///manduo?user=postgres&sslmode=disable'
export MANDUO_DATABASE_URL='postgres:///manduo?user=manduo_app&sslmode=disable'
cd "$root/api"
go build -tags manduodev -o "$OPNGW_DEV_OUT/manduo" ./cmd/manduo

if [[ "$component" == worker ]]; then
  wait_for_api
  export MANDUO_SECRET_KEY="$(cat "$state/manduo-secret-key")"
  exec "$OPNGW_DEV_OUT/manduo" worker
fi

pg_bin=${MANDUO_PG_BIN:-}
if [[ -z "$pg_bin" ]] && command -v brew >/dev/null; then
  brew_pg="$(brew --prefix postgresql@18)/bin"
  if [[ -x "$brew_pg/postgres" ]]; then pg_bin="$brew_pg"; fi
fi
if [[ -z "$pg_bin" ]] && command -v postgres >/dev/null; then
  pg_bin="$(dirname "$(command -v postgres)")"
fi
if [[ ! -x "$pg_bin/postgres" ]] || [[ "$("$pg_bin/postgres" --version)" != "postgres (PostgreSQL) 18."* ]]; then
  echo "Manduo benötigt PostgreSQL 18. Setze MANDUO_PG_BIN auf dessen bin-Verzeichnis." >&2
  exit 1
fi

data="$state/postgres"
mkdir -p -m 700 "$socket"
if [[ ! -f "$data/PG_VERSION" ]]; then
  "$pg_bin/initdb" -D "$data" -U postgres --auth-local=trust --auth-host=scram-sha-256 \
    --encoding=UTF8 --no-locale >/dev/null
fi
if [[ "$(cat "$data/PG_VERSION")" != 18 ]]; then
  echo "Manduo erwartet einen PostgreSQL-18-Datenordner: $data" >&2
  exit 1
fi

if [[ ! -f "$state/manduo-secret-key" ]]; then
  (umask 077; openssl rand -base64 32 > "$state/manduo-secret-key")
fi
export MANDUO_SECRET_KEY="$(cat "$state/manduo-secret-key")"
export MANDUO_LISTEN="127.0.0.1:$PORT"

"$pg_bin/postgres" -D "$data" -h '' -k "$socket" > "$state/postgres.log" 2>&1 &
pg_pid=$!
cleanup() {
  unlink "$ready" 2>/dev/null || true
  if [[ -n "${api_pid:-}" ]]; then kill -TERM "$api_pid" 2>/dev/null || true; fi
  kill -INT "$pg_pid" 2>/dev/null || true
  wait "$pg_pid" 2>/dev/null || true
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
for ((i = 0; i < 30; i++)); do
  "$pg_bin/pg_isready" -q -U postgres && break
  kill -0 "$pg_pid" 2>/dev/null || break
  sleep 1
done
if ! "$pg_bin/pg_isready" -q -U postgres; then
  cat "$state/postgres.log" >&2
  exit 1
fi

psql=("$pg_bin/psql" -X -U postgres -v ON_ERROR_STOP=1)
if [[ -z "$("${psql[@]}" -d postgres -Atc "SELECT 1 FROM pg_roles WHERE rolname = 'manduo_app'")" ]]; then
  "${psql[@]}" -d postgres -f dev/init.sql >/dev/null
fi
if [[ -z "$("${psql[@]}" -d postgres -Atc "SELECT 1 FROM pg_database WHERE datname = 'manduo'")" ]]; then
  "$pg_bin/createdb" -U postgres manduo
fi
"$OPNGW_DEV_OUT/manduo" migrate
"${psql[@]}" -d manduo -f dev/seed.sql >/dev/null
printf '%s\n' "$PORT" > "$ready.tmp"
mv -f "$ready.tmp" "$ready"
"$OPNGW_DEV_OUT/manduo" serve &
api_pid=$!
wait "$api_pid"
