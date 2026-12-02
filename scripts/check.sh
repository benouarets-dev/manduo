#!/usr/bin/env bash
# Alle Prüfungen. Die Datenbanktests werden hier nie übersprungen.
# Schont SSD und Speicher: räumt verwaiste Test-DBs, Go-Testcache und Build-Caches automatisch auf.
set -euo pipefail
cd "$(dirname "$0")/.."

export NEXT_TELEMETRY_DISABLED=1
docker compose up -d --wait
export MANDUO_TEST_OWNER_URL='postgres://postgres:postgres@127.0.0.1:54329/manduo'

schema="$(mktemp)"
cleanup() {
  rm -f "$schema"
  rm -rf web/.next/cache web/.next/dev/cache 2>/dev/null || true
}
trap cleanup EXIT

cd api
unformatted="$(gofmt -l .)"
[ -z "$unformatted" ] || { echo "gofmt: $unformatted"; exit 1; }
go vet ./...
go test -race -count=1 ./...
go test -tags manduodev ./cmd/manduo ./internal/config ./internal/identity
go clean -testcache

cd ../web
pnpm install --frozen-lockfile
pnpm exec openapi-typescript ../api/openapi.yaml -o "$schema"
cmp "$schema" lib/api-schema.ts || { echo "Veraltet: pnpm generate"; exit 1; }
rm -rf .next/cache .next/dev
pnpm exec next typegen
pnpm lint
pnpm typecheck
pnpm build
rm -rf .next/cache
