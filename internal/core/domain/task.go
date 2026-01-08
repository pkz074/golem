package domain

import (
	"time"
)

type TaskStatus string

const (
	TaskStatusQueued    TaskStatus = "QUEUED"
	TaskStatusStarted   TaskStatus = "STARTED"
	TaskStatusCompleted TaskStatus = "COMPLETED"
	TaskStatusFailed    TaskStatus = "FAILED"
)

type Task struct {
	ID        string
	Type      string
	Payload   []byte
	Status    TaskStatus
	WorkerID  string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func NewTask(taskType string, payload []byte) *Task {

	return &Task{Type: taskType, Payload: payload, Status: TaskStatusQueued, CreatedAt: time.Now(), UpdatedAt: time.Now()}
}
