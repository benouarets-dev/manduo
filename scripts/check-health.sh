#!/usr/bin/env bash
# Read-only checks for the local Manduo/opngw stack.
set -euo pipefail

api_url=${MANDUO_HEALTH_API_URL:-http://127.0.0.1:8089}
web_url=${APP_ORIGIN:-http://localhost:3009}
issuer_url=${OIDC_ISSUER:-http://localhost:3012}
gateway_url=${MANDUO_HEALTH_GATEWAY_URL:-https://localhost:8445/v1/portals/benouarets}
failed=0

probe() {
  local label=$1 expected=$2 url=$3 status
  shift 3
  if status=$(curl -sS --max-time 5 -o /dev/null -w '%{http_code}' "$@" -- "$url") && [[ "$status" == "$expected" ]]; then
    printf 'OK      %-21s HTTP %s\n' "$label" "$status"
  else
    printf 'FEHLER  %-21s HTTP %s (erwartet %s)\n' "$label" "${status:-000}" "$expected" >&2
    failed=1
  fi
}

probe "API-Prozess" 204 "${api_url%/}/healthz"
probe "API und PostgreSQL" 204 "${api_url%/}/readyz"
probe "Web" 200 "${web_url%/}/auth/problem"
probe "OIDC-Discovery" 200 "${issuer_url%/}/.well-known/openid-configuration"
if [[ -n "${NODE_EXTRA_CA_CERTS:-}" ]]; then
  probe "opngw zum API-Ziel" 200 "$gateway_url" --cacert "$NODE_EXTRA_CA_CERTS"
else
  probe "opngw zum API-Ziel" 200 "$gateway_url"
fi
if [[ -n "${MANDUO_HEALTH_API_METRICS_URL:-}" ]]; then
  probe "API-Metriken" 200 "$MANDUO_HEALTH_API_METRICS_URL"
fi
if [[ -n "${MANDUO_HEALTH_WORKER_METRICS_URL:-}" ]]; then
  probe "Worker-Metriken" 200 "$MANDUO_HEALTH_WORKER_METRICS_URL"
fi
exit "$failed"
