package postgres

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pkz074/golem/internal/core/domain"
)

func leaseTestRepo(t *testing.T) (*sql.DB, *TaskRepository) {
	t.Helper()
	dsn := os.Getenv("GOLEM_TEST_DSN")
	if dsn == "" {
		t.Skip("set GOLEM_TEST_DSN for PostgreSQL integration tests")
	}
	cfg, err := pgx.ParseConfig(dsn)
	must(t, err)
	schema := "test_" + uuid.New().String()[:8]
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec("CREATE SCHEMA " + schema)
	must(t, err)
	t.Cleanup(func() {
		_, err := db.Exec("DROP SCHEMA " + schema + " CASCADE")
		if err != nil {
			t.Error(err)
		}
	})
	for _, name := range []string{"001_init_schema.up.sql", "002_task_leases.up.sql"} {
		sql, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "migrations", name))
		must(t, err)
		_, err = db.Exec(string(sql))
		must(t, err)
	}
	return db, NewTaskRepository(db)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestLeaseCapacityAndConcurrentWorkers(t *testing.T) {
	_, repo := leaseTestRepo(t)
	ctx := context.Background()
	for range 6 {
		must(t, repo.Save(ctx, domain.NewTask("test", nil)))
	}
	var group sync.WaitGroup
	results := make(chan *domain.Task, 12)
	for range 12 {
		group.Add(1)
		go func() {
			defer group.Done()
			task, err := repo.Claim(ctx, "same-worker", time.Minute)
			if err != nil {
				t.Error(err)
				return
			}
			results <- task
		}()
	}
	group.Wait()
	close(results)
	count := 0
	for task := range results {
		if task != nil {
			count++
			if task.Status != domain.TaskStatusLeased {
				t.Errorf("unexpected status %s", task.Status)
			}
		}
	}
	if count != 1 {
		t.Fatalf("one worker should hold one lease, got %d", count)
	}
	for _, name := range []string{"different-a", "different-b"} {
		task, err := repo.Claim(ctx, name, time.Minute)
		must(t, err)
		if task == nil {
			t.Fatalf("worker %s did not claim an available task", name)
		}
	}
}

func TestLeaseRecoveryFencesEarlierAttempts(t *testing.T) {
	db, repo := leaseTestRepo(t)
	ctx := context.Background()
	saved := domain.NewTask("test", nil)
	must(t, repo.Save(ctx, saved))
	if saved.ID == "" {
		t.Fatal("task save did not assign an ID")
	}
	expire := func() {
		_, err := db.Exec("UPDATE tasks SET lease_expires_at=clock_timestamp()-interval '1 second' WHERE id=$1", saved.ID)
		must(t, err)
		n, err := repo.RecoverExpired(ctx, 3)
		must(t, err)
		if n != 1 {
			t.Fatalf("expected one recovery, got %d", n)
		}
	}
	claim := func(number int) *domain.Task {
		task, err := repo.Claim(ctx, "worker", time.Minute)
		must(t, err)
		if task == nil || task.ID != saved.ID || task.Attempt != number {
			t.Fatalf("unexpected claim: %+v", task)
		}
		return task
	}
	first := claim(1)
	if err := repo.Finish(ctx, first.ID, first.WorkerID, first.AttemptToken, domain.TaskStatusCompleted); !errors.Is(err, domain.ErrStaleAttempt) {
		t.Fatalf("accepted completion without execution acknowledgement: %v", err)
	}
	expire()
	second := claim(2)
	must(t, repo.Acknowledge(ctx, second.ID, second.WorkerID, second.AttemptToken, time.Minute))
	must(t, repo.Renew(ctx, second.ID, second.WorkerID, second.AttemptToken, time.Minute))
	if err := repo.Finish(ctx, first.ID, first.WorkerID, first.AttemptToken, domain.TaskStatusCompleted); !errors.Is(err, domain.ErrStaleAttempt) {
		t.Fatalf("old token altered newer attempt: %v", err)
	}
	expire()
	third := claim(3)
	must(t, repo.Acknowledge(ctx, third.ID, third.WorkerID, third.AttemptToken, time.Minute))
	expire()
	task, err := repo.GetByID(ctx, saved.ID)
	must(t, err)
	if task.Status != domain.TaskStatusFailed {
		t.Fatalf("attempt cap did not fail task: %s", task.Status)
	}
	none, err := repo.Claim(ctx, "worker", time.Minute)
	must(t, err)
	if none != nil {
		t.Fatalf("retried exhausted task: %+v", none)
	}
}

func TestDuplicateCompletionIsIdempotent(t *testing.T) {
	_, repo := leaseTestRepo(t)
	ctx := context.Background()
	must(t, repo.Save(ctx, domain.NewTask("test", nil)))
	task, err := repo.Claim(ctx, "worker", time.Minute)
	must(t, err)
	if task == nil {
		t.Fatal("expected to claim the submitted task")
	}
	must(t, repo.Acknowledge(ctx, task.ID, task.WorkerID, task.AttemptToken, time.Minute))
	for range 2 {
		must(t, repo.Finish(ctx, task.ID, task.WorkerID, task.AttemptToken, domain.TaskStatusCompleted))
	}
	err = repo.Finish(ctx, task.ID, task.WorkerID, task.AttemptToken, domain.TaskStatusFailed)
	if !errors.Is(err, domain.ErrStaleAttempt) {
		t.Fatalf("conflicting final status accepted: %v", err)
	}
}
