package grpc

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/pkz074/golem/api/proto"
	"github.com/pkz074/golem/internal/core/domain"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type scheduler interface {
	Submit(context.Context, string, []byte) (*domain.Task, error)
	Claim(context.Context, string) (*domain.Task, error)
	Acknowledge(context.Context, string, string, string) error
	Renew(context.Context, string, string, string) error
	Finish(context.Context, string, string, string, domain.TaskStatus) error
}

type GRPCHandler struct {
	service scheduler
	// ensure forward compatibility if the proto changes
	proto.UnimplementedSchedulerServer
}

func NewGRPCHandler(service scheduler) *GRPCHandler {
	return &GRPCHandler{service: service}
}
func (h *GRPCHandler) SubmitTask(ctx context.Context, req *proto.SubmitTaskRequest) (*proto.SubmitTaskResponse, error) {

	tasksReceived.Inc()

	if req.Type == "" {
		return nil, status.Error(codes.InvalidArgument, "task type is required")
	}

	task, err := h.service.Submit(ctx, req.Type, req.Payload)
	if err != nil {
		log.Printf("submit task: %v", err)
		return nil, status.Error(codes.Internal, "failed to submit task")
	}

	return &proto.SubmitTaskResponse{
		TaskId: task.ID,
		Status: string(task.Status),
	}, nil
}

// ConnectWorker is a long poll with one delivery per stream. A worker requests
// another stream only after finishing its current task.
func (h *GRPCHandler) ConnectWorker(req *proto.WorkerConnectRequest, stream proto.Scheduler_ConnectWorkerServer) error {
	if req.WorkerId == "" {
		return status.Error(codes.InvalidArgument, "worker ID is required")
	}
	if !req.LeaseProtocol {
		return status.Error(codes.FailedPrecondition, "worker must support attempt leases")
	}
	ctx := stream.Context()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		task, err := h.service.Claim(ctx, req.WorkerId)
		if err != nil {
			if ctx.Err() != nil {
				return status.FromContextError(ctx.Err()).Err()
			}
			log.Printf("claim task: %v", err)
			return status.Error(codes.Unavailable, "claim failed")
		}
		if task != nil {
			return stream.Send(&proto.TaskEvent{
				TaskId: task.ID, TaskType: task.Type, Payload: task.Payload,
				AttemptToken: task.AttemptToken, Attempt: int32(task.Attempt),
			})
		}
		select {
		case <-ctx.Done():
			return status.FromContextError(ctx.Err()).Err()
		case <-ticker.C:
		}
	}
}

func (h *GRPCHandler) ReportTaskStatus(ctx context.Context, req *proto.TaskStatusRequest) (*proto.Empty, error) {
	if _, err := uuid.Parse(req.TaskId); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid task ID")
	}
	if _, err := uuid.Parse(req.AttemptToken); err != nil || req.WorkerId == "" {
		return nil, status.Error(codes.InvalidArgument, "worker ID and attempt token are required")
	}
	id, worker, token := req.TaskId, req.WorkerId, req.AttemptToken
	var err error
	switch req.Status {
	case proto.TaskStatusRequest_STARTED:
		err = h.service.Acknowledge(ctx, id, worker, token)
	case proto.TaskStatusRequest_RENEW:
		err = h.service.Renew(ctx, id, worker, token)
	case proto.TaskStatusRequest_COMPLETED:
		err = h.service.Finish(ctx, id, worker, token, domain.TaskStatusCompleted)
	case proto.TaskStatusRequest_FAILED:
		err = h.service.Finish(ctx, id, worker, token, domain.TaskStatusFailed)
	default:
		return nil, status.Error(codes.InvalidArgument, "unknown task status")
	}
	if errors.Is(err, domain.ErrStaleAttempt) {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	if err != nil {
		log.Printf("report task status: %v", err)
		return nil, status.Error(codes.Internal, "failed to report task status")
	}
	return &proto.Empty{}, nil
}

var (
	tasksReceived = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "golem_tasks_received_total",
		Help: "Total number of tasks received",
	})
)

func init() {
	prometheus.MustRegister(tasksReceived)
}
