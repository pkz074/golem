#!/usr/bin/env bash
set -euo pipefail
: "${POSTGRES_BIN:?}"
root=$(cd "$(dirname "$0")/../../.." && pwd)
export PATH="$POSTGRES_BIN:$PATH"
if pg_isready -h 127.0.0.1 -p 55437 -U bench -d postgres -q; then
    echo 'Port 55437 already serves PostgreSQL. Use an isolated test host.' >&2
    exit 1
fi
tmp=$(mktemp -d)
initdb -D "$tmp" --no-locale -A trust -U bench >/dev/null
postgres -D "$tmp" -h 127.0.0.1 -p 55437 -k '' >"$tmp/server.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; rm -rf -- "$tmp"' EXIT
for _ in {1..30}; do
    pg_isready -h 127.0.0.1 -p 55437 -U bench -d postgres -q && break
    sleep .2
done
cd "$root"
GOLEM_TEST_DSN='postgres://bench@127.0.0.1:55437/postgres?sslmode=disable' go test -race -count=1 -v ./...
