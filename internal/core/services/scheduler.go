package services

import (
	"context"

	"github.com/pkz074/golem/internal/core/domain"
	"github.com/pkz074/golem/internal/core/ports"
)

type SchedulerService struct {
	repo ports.TaskRepository
}

func NewSchedulerService(repo ports.TaskRepository) *SchedulerService {

	return &SchedulerService{repo: repo}
}

func (s *SchedulerService) Submit(ctx context.Context, taskType string, payload []byte) (*domain.Task, error) {

	task := domain.NewTask(taskType, payload)

	if err := s.repo.Save(ctx, task); err != nil {
		return nil, err
	}
	return task, nil
}
func (s *SchedulerService) FetchNextTask(ctx context.Context, workerID string) (*domain.Task, error) {

	return s.repo.GetNextPending(ctx, workerID)
}

func (s *SchedulerService) CompleteTask(ctx context.Context, taskId string, workerID string) error {

	return s.repo.UpdateStatus(ctx, taskId, domain.TaskStatusCompleted, workerID)
}

func (s *SchedulerService) FailTask(ctx context.Context, taskId string, workerID string, errorMsg string) error {

	return s.repo.UpdateStatus(ctx, taskId, domain.TaskStatusFailed, workerID)
}
