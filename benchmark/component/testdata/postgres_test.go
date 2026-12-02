package benchmark

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pkz074/golem/internal/adapters/repository/postgres"
	"github.com/pkz074/golem/internal/core/domain"
	"github.com/pkz074/golem/internal/core/services"
)

func BenchmarkPostgresTaskLifecycle(b *testing.B) {
	dsn := os.Getenv("GOLEM_BENCH_DSN")
	if dsn == "" {
		b.Skip("set GOLEM_BENCH_DSN to a PostgreSQL benchmark database")
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		b.Fatal(err)
	}
	schema := fmt.Sprintf("golem_bench_%d_%d", os.Getpid(), time.Now().UnixNano())
	config.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*config)
	b.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(8)
	ctx := context.Background()
	exec := func(query string) {
		b.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			b.Fatal(err)
		}
	}
	exec("CREATE SCHEMA " + schema)
	b.Cleanup(func() {
		if _, err := db.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			b.Error(err)
		}
	})
	migration, err := os.ReadFile("../migrations/001_init_schema.up.sql")
	if err != nil {
		b.Fatal(err)
	}
	exec(string(migration))
	service := services.NewSchedulerService(postgres.NewTaskRepository(db))
	payload := []byte("{}")
	var claimRetries atomic.Uint64
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := service.Submit(ctx, "benchmark", payload); err != nil {
				b.Error(err)
				return
			}
			var task *domain.Task
			var err error
			for attempt := 0; attempt < 32; attempt++ {
				task, err = service.FetchNextTask(ctx, "benchmark-worker")
				if err != nil || task != nil {
					break
				}
				claimRetries.Add(1)
				runtime.Gosched()
			}
			if err != nil || task == nil || task.Status != domain.TaskStatusStarted {
				b.Errorf("claim failed: %v", err)
				return
			}
			if err := service.CompleteTask(ctx, task.ID, "benchmark-worker"); err != nil {
				b.Error(err)
				return
			}
		}
	})
	b.StopTimer()
	b.ReportMetric(float64(claimRetries.Load())/float64(b.N), "claim-retries/op")
	var completed int
	err = db.QueryRowContext(ctx, "SELECT count(*) FROM tasks WHERE status = $1", domain.TaskStatusCompleted).Scan(&completed)
	if err != nil || completed != b.N {
		b.Fatalf("completed %d of %d tasks: %v", completed, b.N, err)
	}
}
