package benchmark

import (
	"context"
	"testing"

	"github.com/pkz074/golem/internal/core/domain"
	"github.com/pkz074/golem/internal/core/ports"
	"github.com/pkz074/golem/internal/core/services"
)

// discardRepository isolates the service's cost of constructing and submitting a task.
type discardRepository struct {
	ports.TaskRepository
}

func (discardRepository) Save(_ context.Context, _ *domain.Task) error { return nil }

func BenchmarkSubmitService(b *testing.B) {
	service := services.NewSchedulerService(discardRepository{})
	ctx := context.Background()
	payload := []byte("{}")
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			task, err := service.Submit(ctx, "benchmark", payload)
			if err != nil || task.Status != domain.TaskStatusQueued {
				b.Errorf("submit failed: %v", err)
				return
			}
		}
	})
}
