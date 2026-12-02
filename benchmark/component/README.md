# Golem scheduler benchmark


These archived results pin commit `fff7a7c1541173ff4c1b894a770d84168c419558`. Use a separate checkout at that commit and copy `benchmark/component/testdata/*.go` into a new `benchmark/` directory there before running the commands below. The historical Go files stay under `testdata/` here so the current Go test suite targets the current implementation.

From the repository root, point the benchmark at a PostgreSQL test database where your role can create schemas:

```sh
export GOLEM_BENCH_DSN='postgres://user:REPLACE_WITH_LOCAL_PASSWORD@localhost:5432/golem_db?sslmode=disable'
go test ./benchmark -run '^$' -bench . -benchmem -benchtime=750ms -count=5 -cpu=1,4
```

The lifecycle benchmark calls the real scheduler and PostgreSQL adapter to submit, claim and complete each task with a two-byte payload. Each run applies the project migration in a fresh schema, checks the completed row count and drops the schema. The pool allows eight open connections. Concurrent clients retry empty claims because the adapter uses `FOR UPDATE SKIP LOCKED`. Empty claim retries are included in the measured time and reported per operation.

The four-client median was 51.52 µs/op, or approximately 19,400 completed lifecycles/s. Parallel wall-clock time per operation measures aggregate throughput. This workload calls the scheduler directly. It excludes gRPC, worker polling, and execution of task payloads. The separate submit benchmark uses a no-op repository to isolate task creation in the service.

The raw measurements in [results.txt](results.txt) were collected on a Linux x86-64 workspace with an AMD EPYC 9V45, Go 1.26.3 and local PostgreSQL 17.12 with synchronous commit and fsync enabled. The first line identifies the application commit.

The [initial failed run](initial-failed-results.txt) records why the component harness retries empty claims.
