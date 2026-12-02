# Durable scheduling

The original coordinator kept reading the queue after sending a task. gRPC could queue several deliveries behind a serial worker while other workers slept on an empty queue. The original SQL marked a task STARTED during claim, before worker execution, and had no expiration or ownership fencing.

The new server delivers at most one task per stream. A worker opens the next stream after finishing or abandoning its current attempt. PostgreSQL enforces one active lease per worker ID with a partial unique index, including concurrent connections. A claim changes QUEUED to LEASED. An acknowledgment with the current token changes LEASED to STARTED. The worker requests a renewal every 750 ms during execution. The lease lasts three seconds, using the database clock. A coordinator sweep runs every 250 ms and requeues up to 128 expired claims at a time. Expiration of the third claim marks the task FAILED. An explicit worker FAILED report is also terminal.

The deadline, worker ID and random attempt token fence acknowledgment, renewal and completion. The same terminal result may be reported again with the same token. A conflicting result or stale token is rejected. Report fencing protects the database transition. Task code with outside effects still needs idempotency or its own fencing, because a task can execute across multiple attempts. This is bounded retry delivery, with at most three claim attempts per ordinary task. Successful execution or permanent availability is not guaranteed. The existing worker executes a simulated timer rather than an application payload.

Stop the old workers and coordinator before applying migration 002 to an existing database. The migration requeues legacy STARTED rows. Consider external side effects before replaying those tasks. Deploy the new coordinator and workers together. The server rejects workers that omit lease protocol support. Existing submit-only clients can still submit via the existing RPC. Deployments using an existing PostgreSQL data volume must apply migration 002 explicitly because initialization scripts only run for a new database.

## Reproduction

From the repository root with Go 1.26.3 and the original baseline commit available in Git history:

```sh
bash benchmark/end-to-end/phase3/build.sh
POSTGRES_BIN=/path/to/postgresql/bin GOLEM_OUTPUT=benchmark/.local/golem-phase3 \
  taskset -c 4-8 bash benchmark/end-to-end/phase3/run.sh
GOLEM_SUITE=sustained POSTGRES_BIN=/path/to/postgresql/bin GOLEM_OUTPUT=benchmark/.local/golem-sustained \
  taskset -c 0-3 bash benchmark/end-to-end/phase3/run.sh
GOLEM_SUITE=recovery POSTGRES_BIN=/path/to/postgresql/bin GOLEM_OUTPUT=benchmark/.local/golem-recovery \
  taskset -c 4-8 bash benchmark/end-to-end/phase3/run.sh
```

Adjust the CPU IDs to your machine. Use a fresh output directory.

[Burst comparison](burst-comparison.md) · [Sustained results](sustained-summary.md) · [Worker termination data](worker-termination.csv) · [Recovery plot](worker-recovery.png)

The burst comparison uses Phase 2 as its historical before run. Each worker count has five measured repeats after a warm-up burst. The sustained suite runs three repeats at 4 and 16 workers with 25 ms, 250 ms and 2 s timers, a two-second arrival warm-up, and a six-second arrival window followed by a drain. It targets 65% of timer capacity with a 100 submissions/s cap. Raw sustained events are stored as gzip-compressed JSONL.

Use a non-root account, PostgreSQL 17.12 to match the record, and free ports 5432, 50051 and 9090. The runner creates a temporary loopback database.

Regenerate the CSVs and plots from the checked-in data with `python3 benchmark/end-to-end/phase3/analyze.py` and Matplotlib. The script rewrites derived outputs in the same directory.
