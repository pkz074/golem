package services

import (
	"context"
	"time"

	"github.com/pkz074/golem/internal/core/domain"
	"github.com/pkz074/golem/internal/core/ports"
)

const (
	LeaseDuration = 3 * time.Second
	MaxAttempts   = 3
)

type LeaseRepository interface {
	ports.TaskRepository
	Claim(context.Context, string, time.Duration) (*domain.Task, error)
	Acknowledge(context.Context, string, string, string, time.Duration) error
	Renew(context.Context, string, string, string, time.Duration) error
	Finish(context.Context, string, string, string, domain.TaskStatus) error
	RecoverExpired(context.Context, int) (int64, error)
}

type LeaseScheduler struct {
	*SchedulerService
	repo LeaseRepository
}

func NewLeaseScheduler(repo LeaseRepository) *LeaseScheduler {
	return &LeaseScheduler{SchedulerService: NewSchedulerService(repo), repo: repo}
}

func (s *LeaseScheduler) Claim(ctx context.Context, worker string) (*domain.Task, error) {
	return s.repo.Claim(ctx, worker, LeaseDuration)
}

func (s *LeaseScheduler) Acknowledge(ctx context.Context, id, worker, token string) error {
	return s.repo.Acknowledge(ctx, id, worker, token, LeaseDuration)
}

func (s *LeaseScheduler) Renew(ctx context.Context, id, worker, token string) error {
	return s.repo.Renew(ctx, id, worker, token, LeaseDuration)
}

func (s *LeaseScheduler) Finish(ctx context.Context, id, worker, token string, status domain.TaskStatus) error {
	return s.repo.Finish(ctx, id, worker, token, status)
}

func (s *LeaseScheduler) RecoverExpired(ctx context.Context) (int64, error) {
	return s.repo.RecoverExpired(ctx, MaxAttempts)
}
