#!/usr/bin/env bash
# Synthetic query-plan and row-lock checks using the repository's actual claim SQL.
set -euo pipefail
: "${POSTGRES_BIN:?Set the PostgreSQL binary directory}"
: "${PG_DIAGNOSTIC_OUTPUT:?Set a new output directory}"
root=$(cd "$(dirname "$0")/../../.." && pwd)
mkdir "$PG_DIAGNOSTIC_OUTPUT"
out=$(realpath "$PG_DIAGNOSTIC_OUTPUT")
cd "$out"
export PATH="$POSTGRES_BIN:$PATH"
export PGHOST=127.0.0.1 PGPORT=55436 PGUSER=bench PGDATABASE=postgres
if pg_isready -q; then
  echo 'Diagnostic port 55436 already in use' >&2
  exit 1
fi
tmp=$(mktemp -d)
initdb -D "$tmp" --no-locale -A trust -U "$PGUSER" >"$out/initdb.log"
postgres -D "$tmp" -h "$PGHOST" -p "$PGPORT" -k '' >"$out/server.log" 2>&1 &
pg_pid=$!
trap 'kill "$pg_pid" 2>/dev/null || true; wait "$pg_pid" 2>/dev/null || true; rm -rf -- "$tmp"' EXIT
for i in {1..30}; do
  pg_isready -q && break
  sleep .2
done
psql -v ON_ERROR_STOP=1 -X -f "$root/benchmark/.local/phase2/migrations/001_init_schema.up.sql" >"$out/setup.txt"
python3 - "$root" "$out" <<'PY'
from pathlib import Path
import re
import sys
root, out = map(Path, sys.argv[1:])
source = (root/'benchmark/.local/phase2/internal/adapters/repository/postgres/task_repo.go').read_text()
query = re.search(r'GetNextPending.*?query := `(.*?)`', source, re.S).group(1)
(out/'prepare-claim.sql').write_text('PREPARE claim(varchar, varchar) AS\n'+query.strip()+';\n')
PY
psql -v ON_ERROR_STOP=1 -X >"$out/explain.txt" <<SQL
INSERT INTO tasks(id,type,status,created_at,updated_at)
SELECT md5(i::text)::uuid, 'bench',
       CASE WHEN i <= 16 THEN 'QUEUED' ELSE 'COMPLETED' END,
       now()+i*interval '1 ms', now()
FROM generate_series(1,10016) i;
ANALYZE tasks;
\\i prepare-claim.sql
BEGIN;
EXPLAIN (ANALYZE, BUFFERS, WAL) EXECUTE claim('STARTED','diagnostic');
ROLLBACK;
SQL

psql -v ON_ERROR_STOP=1 -X >"$out/lock-holder.txt" <<'SQL' &
BEGIN;
SELECT id FROM tasks WHERE status='QUEUED' ORDER BY created_at LIMIT 1 FOR UPDATE;
SELECT pg_advisory_lock(761102);
SELECT pg_sleep(4);
ROLLBACK;
SQL
holder_pid=$!
ready=false
for i in {1..50}; do
  if [[ $(psql -XAtc "SELECT count(*) FROM pg_locks WHERE locktype='advisory' AND objid=761102 AND granted") == 1 ]]; then
    ready=true
    break
  fi
  sleep .04
done
"$ready"
psql -v ON_ERROR_STOP=1 -X >"$out/lock-claim.txt" <<SQL
\\timing on
SELECT id FROM tasks WHERE status='QUEUED' ORDER BY created_at LIMIT 2;
\\i prepare-claim.sql
BEGIN;
SET LOCAL statement_timeout = '1000ms';
EXECUTE claim('STARTED','diagnostic');
ROLLBACK;
SQL
wait "$holder_pid"
