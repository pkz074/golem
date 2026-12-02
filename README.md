# Golem

Golem is a Go task scheduler with a gRPC coordinator, PostgreSQL-backed queue, separate workers and a Prometheus metrics endpoint. The built-in worker simulates execution with a timer.

## Architecture

The CLI submits tasks to the coordinator. PostgreSQL stores task state and lease ownership. Each idle worker opens a server-streaming RPC that delivers at most one task, then opens another after finishing or abandoning its attempt. Claims use `FOR UPDATE SKIP LOCKED`. A partial unique index enforces one active lease per worker ID.

A claim changes a task from QUEUED to LEASED. Worker acknowledgment changes it to STARTED. Workers renew three-second leases every 750 ms. The coordinator checks for expiration every 250 ms and requeues expired attempts or marks the task FAILED after the third claim. A worker-reported failure is terminal.

Status updates require the current worker ID and attempt token. Identical terminal reports for that attempt are idempotent. A task may execute again after lease expiration. External side effects require their own idempotency or fencing. Database failover and real task execution were outside the benchmark scope.

## Run locally

Requires Go 1.25.5 or later. With Docker Compose, start the database, coordinator, Prometheus and Grafana:

```sh
docker compose -f deploy/docker-compose.yml up --build
```

Once the coordinator reports that it is listening, start a worker and then submit a task from separate terminals:

```sh
go run ./cmd/worker
go run ./cmd/cli -type demo -payload example
```

The worker defaults to an eight-second simulated execution. Set `GOLEM_TASK_DURATION` to a positive Go duration to change that delay.

The Compose credentials are local demo defaults, and published ports bind to loopback. The coordinator uses plaintext gRPC without authentication and a demo database configuration. Deploy the example in a trusted local environment. The optional monitoring stack exposes Go and process metrics and a task submission counter.

For an existing database, stop old workers and the coordinator, apply [migration 002](migrations/002_task_leases.up.sql) explicitly, then upgrade the coordinator and workers together. The migration requeues legacy STARTED rows, which may need reconciliation if they performed external work. PostgreSQL container initialization only applies migrations automatically on a fresh volume.

## Performance

Phase 2 and Phase 3 used real coordinator and worker processes with local PostgreSQL and a simulated eight-second task runtime. Each setting ran five measured bursts of one task per worker with an approximately 21-second observation cutoff.

| Workers | Completed / offered before → after | Median completed tasks/s before → after |
| ---: | ---: | ---: |
| 1 | 5/5 → 5/5 | 0.117 → 0.125 |
| 2 | 10/10 → 10/10 | 0.235 → 0.250 |
| 4 | 16/20 → 20/20 | 0.143 → 0.499 |
| 8 | 16/40 → 40/40 | 0.190 → 0.987 |
| 16 | 20/80 → 80/80 | 0.190 → 1.974 |

All three interrupted tasks retried in the matched Phase 3 worker-kill trials. One completed by the roughly 17-second cutoff. In a separate 23-second follow-up all three completed. These are bounded local observations. The separate component benchmark measures the scheduler and PostgreSQL without the gRPC worker path.

[Benchmark index](benchmark/README.md) · [Phase 3 methods and raw results](benchmark/end-to-end/phase3/README.md) · [Burst comparison](benchmark/end-to-end/phase3/burst-comparison.png)

## Verify

```sh
go test ./...
go test -race ./...
go vet ./...
POSTGRES_BIN=/path/to/postgresql/bin bash benchmark/end-to-end/phase3/test-postgres.sh
```

The last command runs the full race-enabled suite with PostgreSQL integration tests in a temporary local database.
