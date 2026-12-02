package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pkz074/golem/internal/core/domain"
)

// Claim reserves one task without implying the worker has started executing it.
func (r *TaskRepository) Claim(ctx context.Context, worker string, lease time.Duration) (*domain.Task, error) {
	task := &domain.Task{WorkerID: worker, AttemptToken: uuid.NewString()}
	err := r.db.QueryRowContext(ctx, `
		UPDATE tasks SET status='LEASED', worker_id=$1, attempt=attempt+1,
			lease_token=$2, lease_expires_at=clock_timestamp()+$3::bigint*interval '1 millisecond',
			updated_at=clock_timestamp()
		WHERE id=(
			SELECT id FROM tasks WHERE status='QUEUED' AND NOT EXISTS (
				SELECT 1 FROM tasks WHERE worker_id=$1 AND status IN ('LEASED','STARTED') AND lease_token IS NOT NULL)
			ORDER BY created_at,id FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING id,type,payload,status,attempt,created_at,updated_at`,
		worker, task.AttemptToken, lease.Milliseconds()).Scan(&task.ID, &task.Type, &task.Payload,
		&task.Status, &task.Attempt, &task.CreatedAt, &task.UpdatedAt)
	var pgErr *pgconn.PgError
	if errors.Is(err, sql.ErrNoRows) || (errors.As(err, &pgErr) && pgErr.Code == "23505" &&
		pgErr.ConstraintName == "idx_tasks_worker_inflight") {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return task, nil
}

func (r *TaskRepository) Acknowledge(ctx context.Context, id, worker, token string, lease time.Duration) error {
	return r.extend(ctx, id, worker, token, lease, true)
}

func (r *TaskRepository) Renew(ctx context.Context, id, worker, token string, lease time.Duration) error {
	return r.extend(ctx, id, worker, token, lease, false)
}

func (r *TaskRepository) extend(ctx context.Context, id, worker, token string, lease time.Duration, allowLeased bool) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE tasks SET status='STARTED', lease_expires_at=clock_timestamp()+$4::bigint*interval '1 millisecond',
			updated_at=clock_timestamp()
		WHERE id=$1 AND worker_id=$2 AND lease_token=$3 AND lease_expires_at>clock_timestamp()
		  AND (status='STARTED' OR ($5 AND status='LEASED'))`, id, worker, token, lease.Milliseconds(), allowLeased)
	return requireUpdate(result, err)
}

func (r *TaskRepository) Finish(ctx context.Context, id, worker, token string, status domain.TaskStatus) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE tasks SET status=$4, lease_expires_at=NULL, updated_at=clock_timestamp()
		WHERE id=$1 AND worker_id=$2 AND lease_token=$3
			AND status='STARTED' AND lease_expires_at>clock_timestamp()`, id, worker, token, status)
	err = requireUpdate(result, err)
	if !errors.Is(err, domain.ErrStaleAttempt) {
		return err
	}
	// A retried terminal status report with the same attempt is idempotent.
	var alreadyFinished bool
	err = r.db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM tasks WHERE id=$1 AND worker_id=$2 AND lease_token=$3 AND status=$4)`,
		id, worker, token, status).Scan(&alreadyFinished)
	if err != nil {
		return err
	}
	if !alreadyFinished {
		return domain.ErrStaleAttempt
	}
	return nil
}

func (r *TaskRepository) RecoverExpired(ctx context.Context, maxAttempts int) (int64, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE tasks SET status=CASE WHEN attempt >= $1 THEN 'FAILED' ELSE 'QUEUED' END,
			worker_id=NULL, lease_token=NULL, lease_expires_at=NULL, updated_at=clock_timestamp()
		WHERE id IN (
			SELECT id FROM tasks WHERE status IN ('LEASED','STARTED') AND lease_expires_at<=clock_timestamp()
			ORDER BY lease_expires_at FOR UPDATE SKIP LOCKED LIMIT 128)`, maxAttempts)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func requireUpdate(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return domain.ErrStaleAttempt
	}
	return err
}
