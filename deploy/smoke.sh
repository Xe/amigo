#!/bin/sh
# Exercise the staging image locally without making any OTP requests.
set -eu
export COMPOSE_PROJECT_NAME="amigo-smoke-$$"
export POSTGRES_PASSWORD="$(openssl rand -hex 32)"
export SESSION_KEY="$(openssl rand -hex 32)"
export TWILIO_ACCOUNT_SID="AC00000000000000000000000000000000"
export TWILIO_VERIFY_SERVICE_SID="VA00000000000000000000000000000000"
export TWILIO_AUTH_TOKEN="mock-only"
tmp=$(mktemp -d)
compose() { docker compose --env-file /dev/null -p "$COMPOSE_PROJECT_NAME" "$@"; }
cleanup() {
  compose down --volumes --timeout 5
  rm -f "$tmp/ca.crt" "$tmp/login.html" "$tmp/headers"
  rmdir "$tmp"
}
trap cleanup EXIT
compose up --build --wait --wait-timeout 120
compose cp caddy:/data/caddy/pki/authorities/local/root.crt "$tmp/ca.crt"
get() { curl --ipv4 --cacert "$tmp/ca.crt" --fail --silent --show-error "$@"; }
get https://localhost:8443/readyz
get -D "$tmp/headers" https://localhost:8443/auth/start > "$tmp/login.html"
grep -iq '^set-cookie: csrf=.*secure' "$tmp/headers"
grep -q 'name="phone"' "$tmp/login.html"
if grep -Eq '613 555|Development inbox' "$tmp/login.html"; then exit 1; fi
compose run --rm --no-deps restore-test
