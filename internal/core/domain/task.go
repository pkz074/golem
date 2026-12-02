package domain

import (
	"errors"
	"time"
)

type TaskStatus string

const (
	TaskStatusLeased    TaskStatus = "LEASED"
	TaskStatusQueued    TaskStatus = "QUEUED"
	TaskStatusStarted   TaskStatus = "STARTED"
	TaskStatusCompleted TaskStatus = "COMPLETED"
	TaskStatusFailed    TaskStatus = "FAILED"
)

var ErrStaleAttempt = errors.New("task attempt is stale or invalid")

type Task struct {
	ID           string
	Type         string
	Payload      []byte
	Status       TaskStatus
	WorkerID     string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Attempt      int
	AttemptToken string
}

func NewTask(taskType string, payload []byte) *Task {

	return &Task{Type: taskType, Payload: payload, Status: TaskStatusQueued, CreatedAt: time.Now(), UpdatedAt: time.Now()}
}
