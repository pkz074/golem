#!/usr/bin/env bash
set -euo pipefail
: "${POSTGRES_BIN:?Set the PostgreSQL binary directory}"
: "${GOLEM_OUTPUT:?Set a new output directory}"
root=$(cd "$(dirname "$0")/../../.." && pwd)
mkdir "$GOLEM_OUTPUT"
out=$(realpath "$GOLEM_OUTPUT")
export PATH="$POSTGRES_BIN:$PATH" GOMAXPROCS=2 DB_HOST=127.0.0.1
export GOLEM_DSN='postgres://user@127.0.0.1:5432/golem_db?sslmode=disable'
export GOLEM_RESULTS="$out/events.jsonl" BENCH_BIN="$root/benchmark/.local/phase3"
if pg_isready -h 127.0.0.1 -p 5432 -q; then
  echo 'Port 5432 already serves PostgreSQL. Use an isolated benchmark host.' >&2
  exit 1
fi
dbdir=$(mktemp -d)
initdb -D "$dbdir" --no-locale -A trust -U user >"$out/initdb.log"
postgres -D "$dbdir" -h 127.0.0.1 -p 5432 -k '' >"$out/postgres.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; rm -rf -- "$dbdir"' EXIT
for i in {1..30}; do
  pg_isready -h 127.0.0.1 -p 5432 -q && break
  sleep .2
done
createdb -h 127.0.0.1 -p 5432 -U user golem_db
psql "$GOLEM_DSN" -v ON_ERROR_STOP=1 -f "$root/migrations/001_init_schema.up.sql"
psql "$GOLEM_DSN" -X -c 'SHOW server_version; SHOW synchronous_commit; SHOW fsync; SHOW max_connections; SHOW shared_buffers;' >"$out/settings.txt"
psql "$GOLEM_DSN" -v ON_ERROR_STOP=1 -f "$root/migrations/002_task_leases.up.sql"
"$BENCH_BIN/golem-driver" 2>&1 | tee "$out/driver.log"
psql "$GOLEM_DSN" -X -x -c "SELECT * FROM pg_stat_database WHERE datname='golem_db';" >"$out/pg-stat-database.txt"
