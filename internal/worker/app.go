package worker

import (
	"context"
	"log"
	"time"

	"github.com/pkz074/golem/api/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Worker struct {
	client   proto.SchedulerClient
	workerID string
	duration time.Duration
}

func NewWorker(workerID string) *Worker {
	return &Worker{workerID: workerID, duration: 8 * time.Second}
}

// SetTaskDuration configures the built-in simulated executor.
func (w *Worker) SetTaskDuration(duration time.Duration) {
	w.duration = duration
}

func (w *Worker) Start(coordinatorAddress string) error {
	conn, err := grpc.NewClient(coordinatorAddress, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	w.client = proto.NewSchedulerClient(conn)
	log.Printf("Worker %s connected to %s", w.workerID, coordinatorAddress)
	for {
		if err := w.processTask(); err != nil {
			log.Printf("Worker %s: %v. Retrying in 500ms", w.workerID, err)
			time.Sleep(500 * time.Millisecond)
		}
	}
}

func (w *Worker) processTask() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream, err := w.client.ConnectWorker(ctx, &proto.WorkerConnectRequest{
		WorkerId: w.workerID, CpuCores: 1, LeaseProtocol: true,
	})
	if err != nil {
		return err
	}
	task, err := stream.Recv()
	if err != nil {
		return err
	}
	cancel()

	if err := w.report(task, proto.TaskStatusRequest_STARTED); err != nil {
		return err
	}
	log.Printf("Received Task: %s (Type: %s, attempt: %d)", task.TaskId, task.TaskType, task.Attempt)
	execution := time.NewTimer(w.duration)
	defer execution.Stop()
	heartbeat := time.NewTicker(750 * time.Millisecond)
	defer heartbeat.Stop()
	for {
		select {
		case <-heartbeat.C:
			if err := w.report(task, proto.TaskStatusRequest_RENEW); err != nil {
				return err
			}
		case <-execution.C:
			if err := w.report(task, proto.TaskStatusRequest_COMPLETED); err != nil {
				return err
			}
			log.Printf("Task completed successfully: %s (attempt: %d)", task.TaskId, task.Attempt)
			return nil
		}
	}
}

func (w *Worker) report(task *proto.TaskEvent, state proto.TaskStatusRequest_Status) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := w.client.ReportTaskStatus(ctx, &proto.TaskStatusRequest{
		TaskId: task.TaskId, WorkerId: w.workerID, AttemptToken: task.AttemptToken, Status: state,
	})
	return err
}
