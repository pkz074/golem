package grpc

import (
	"context"
	"fmt"
	"time"

	"github.com/pkz074/golem/api/proto"
	"github.com/pkz074/golem/internal/core/ports"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GRPCHandler struct {
	service ports.TaskService
	// ensure forward compatibility if the proto changes
	proto.UnimplementedSchedulerServer
}

func NewGRPCHandler(service ports.TaskService) *GRPCHandler {
	return &GRPCHandler{service: service}
}
func (h *GRPCHandler) SubmitTask(ctx context.Context, req *proto.SubmitTaskRequest) (*proto.SubmitTaskResponse, error) {

	tasksReceived.Inc()

	if req.Type == "" {
		return nil, status.Error(codes.InvalidArgument, "task type is required")
	}

	task, err := h.service.Submit(ctx, req.Type, req.Payload)
	if err != nil {
		fmt.Printf("FAILED TO SUBMIT TASK: %v\n", err)
		return nil, status.Error(codes.Internal, "failed to submit task")
	}

	return &proto.SubmitTaskResponse{
		TaskId: task.ID,
		Status: string(task.Status),
	}, nil
}

// ConnectWorker is the "Streaming" RPC.
// It keeps the connection open and PUSHES tasks to the worker.
func (h *GRPCHandler) ConnectWorker(req *proto.WorkerConnectRequest, stream proto.Scheduler_ConnectWorkerServer) error {
	workerID := req.WorkerId
	fmt.Printf("ConnectWorker with worker id %s\n", workerID)

	// Until it disconnects
	for {
		task, err := h.service.FetchNextTask(stream.Context(), workerID)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		if task == nil {
			time.Sleep(1 * time.Second)
			continue
		}

		err = stream.Send(&proto.TaskEvent{
			TaskId:   task.ID,
			TaskType: task.Type,
			Payload:  task.Payload,
		})
		if err != nil {
			fmt.Printf("FAILED TO SEND TASK: %v\n", err)
			return err
		}
		fmt.Printf("sent task event: %v\n", workerID)
	}

}

func (h *GRPCHandler) ReportTaskStatus(ctx context.Context, req *proto.TaskStatusRequest) (*proto.Empty, error) {
	var err error

	switch req.Status {
	case proto.TaskStatusRequest_COMPLETED:
		err = h.service.CompleteTask(ctx, req.TaskId, req.WorkerId)

	case proto.TaskStatusRequest_FAILED:
		err = h.service.FailTask(ctx, req.TaskId, req.WorkerId, req.ErrorMessage)

	default:
		return nil, status.Error(codes.InvalidArgument, "unknown task status")
	}
	if err != nil {
		fmt.Printf("FAILED TO REPORT STATUS: %v\n", err)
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
