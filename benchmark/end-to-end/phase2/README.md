# Golem Phase 2 end-to-end report

## Workload and measurement

The repository's unmodified coordinator and workers ran as separate processes against a fresh local PostgreSQL 17.12 instance with the repository's migration, fsync and synchronous commit enabled. The submitted workload traversed the actual gRPC submission RPC, SQL insertion, coordinator claim, gRPC worker stream, worker code and gRPC completion report. Every worker processes tasks serially and uses a fixed 8-second sleep as its synthetic execution step. The worker and coordinator Go processes used GOMAXPROCS=2 and shared logical CPUs 4–8 with the driver and PostgreSQL.

At each setting (1, 2, 4, 8 and 16 worker processes) the harness ran one full workload warm-up trial and five measured trials. It started fresh worker processes and allowed a 1.5 s connection warm-up per trial. The coordinator and database persisted across trials and the task table was truncated between trials. The gRPC client issued a burst of one task per configured worker using back-to-back unary submissions. It stopped observing the batch when all completions were seen or after approximately 21 s. The cutoff means the workload measures bounded-window batch goodput, and comparison of higher worker counts is also a comparison of larger burst sizes.

The harness timestamped each client submission and the receipt of worker log lines in the same driver process using local clock time. Start refers to the worker's “Received Task” line before the synthetic delay. Completion refers to the worker's successful report log after a gRPC acknowledgment, cross-checked against the persisted database status. The harness associated tasks by matching the submitted payload and persisted UUID. These timestamps include pipe-reading overhead. For trials finishing before cutoff, completed/s is measured from first submission to final completion acknowledgment. For capped trials it is the observed count divided by elapsed observation time. Latency percentiles use nearest rank on pooled observations and exclude tasks that had yet to reach the corresponding milestone. The counts alongside the percentiles expose that censoring.

Three additional failure trials each killed a worker after its start log and before its completion report, launched a replacement, and submitted a control task. The victim and control were watched for about 17 seconds from termination. A row still marked STARTED is counted as stranded at that cutoff. It remains persisted. Start events from logs were used to count observed retries or duplicates.

The driver sampled PostgreSQL activity roughly every 200 ms using a separate connection while polling task state. These snapshots can miss short waits. An isolated synthetic diagnostic also ran the identical repository claim query against 10,016 rows (16 queued) and held a row lock on the earliest eligible task in a separate session. See the diagnostic separately from the application trials.

## PostgreSQL diagnostic

On the separate fixture the claim plan used `idx_tasks_status_created` to scan QUEUED rows in order, `LockRows`, and `tasks_pkey` for the update. PostgreSQL reported **0.102 ms** execution time for the single EXPLAIN ANALYZE run, with 16 shared-buffer hits. In the held-lock test the claim skipped the first row and returned the second in **0.326 ms** of client-reported time. The diagnostic transaction was rolled back. These single-run values confirm plan and lock behavior for the fixture. They do not estimate sustained database capacity or contention at higher demand. [Plan](postgres-diagnostic/explain.txt) · [Row-lock check](postgres-diagnostic/lock-claim.txt)

## Reproduction

From the repository root with Go 1.26.3 and the original baseline commit available in Git history:

```sh
bash benchmark/end-to-end/phase2/build.sh
POSTGRES_BIN=/path/to/postgresql/bin GOLEM_OUTPUT=benchmark/.local/golem-phase2 \
  taskset -c 4-8 bash benchmark/end-to-end/phase2/run.sh
POSTGRES_BIN=/path/to/postgresql/bin PG_DIAGNOSTIC_OUTPUT=benchmark/.local/postgres-diagnostic \
  bash benchmark/end-to-end/phase2/postgres-diagnostic.sh
```

Adjust the CPU IDs to your machine. Use a fresh output directory.

[Burst table](golem-table.md) · [Raw events](results/events.jsonl) · [Worker scaling plot](golem-scaling.png)

Use a non-root account, PostgreSQL 17.12 to match the record, and free ports 5432, 50051 and 9090. The runner creates a temporary loopback database.
