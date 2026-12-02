package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib" // Import the driver
	"github.com/pkz074/golem/internal/core/domain"
)

type TaskRepository struct {
	db *sql.DB
}

func NewTaskRepository(db *sql.DB) *TaskRepository {
	return &TaskRepository{db: db}
}

func (r *TaskRepository) Save(ctx context.Context, task *domain.Task) error {

	if task.ID == "" {
		task.ID = uuid.NewString()
	}

	query := `INSERT INTO tasks (id, type, payload, status, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6)`

	_, err := r.db.ExecContext(ctx, query, task.ID, task.Type, task.Payload, task.Status, task.CreatedAt, task.UpdatedAt)
	return err

}
func (r *TaskRepository) GetByID(ctx context.Context, id string) (*domain.Task, error) {

	query := `SELECT id, type, payload, status, worker_id, created_at, updated_at FROM tasks WHERE id = $1`

	row := r.db.QueryRowContext(ctx, query, id)

	var task domain.Task
	var workerID sql.NullString // Handles null safety

	err := row.Scan(&task.ID, &task.Type, &task.Payload, &task.Status, &workerID, &task.CreatedAt, &task.UpdatedAt)

	if err != nil {
		return nil, err
	}

	if workerID.Valid {
		task.WorkerID = workerID.String
	}
	return &task, nil
}
func (r *TaskRepository) UpdateStatus(ctx context.Context, id string, status domain.TaskStatus, workerID string) error {

	query := `UPDATE tasks SET status = $1, worker_id = $2, updated_at = NOW() WHERE id = $3 AND lease_token IS NULL AND attempt = 0`
	_, err := r.db.ExecContext(ctx, query, status, workerID, id)
	return err
}

func (r *TaskRepository) GetNextPending(ctx context.Context, workerID string) (*domain.Task, error) {
	query := `
		UPDATE tasks
		SET status = $1, worker_id = $2, updated_at = NOW()
		WHERE id = (
			SELECT id
			FROM tasks
			WHERE status = 'QUEUED' AND attempt = 0
			ORDER BY created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING id, type, payload, status, created_at, updated_at
	`

	row := r.db.QueryRowContext(ctx, query, domain.TaskStatusStarted, workerID)

	var task domain.Task
	err := row.Scan(&task.ID, &task.Type, &task.Payload, &task.Status, &task.CreatedAt, &task.UpdatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	task.WorkerID = workerID
	return &task, nil
}
