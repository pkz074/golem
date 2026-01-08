package ports

import (
	"context"

	"github.com/pkz074/golem/internal/core/domain"
)

// TaskRepository defines HOW we store data.
type TaskRepository interface {

	// Save inserts a new task
	Save(ctx context.Context, task *domain.Task) error

	// GetByID fetches a specific task
	GetByID(ctx context.Context, id string) (*domain.Task, error)

	// UpdateStatus changes the status (e.g., QUEUED -> STARTED)
	UpdateStatus(ctx context.Context, id string, status domain.TaskStatus, workerID string) error

	// GetNextPending picks the next QUEUED task and locks it for this worker.
	GetNextPending(ctx context.Context, workerID string) (*domain.Task, error)
}

// TaskService defines WHAT our application does.
type TaskService interface {
	Submit(ctx context.Context, taskType string, payload []byte) (*domain.Task, error)
	FetchNextTask(ctx context.Context, workerID string) (*domain.Task, error)
	CompleteTask(ctx context.Context, taskId string, workerID string) error
	FailTask(ctx context.Context, taskId string, workerID string, errorMsg string) error
}
