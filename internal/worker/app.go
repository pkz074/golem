package worker

import (
	"context"
	"fmt"
	"github.com/pkz074/golem/api/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"io"
	"log"
	"time"
)

type Worker struct {
	client   proto.SchedulerClient
	workerID string
}

func NewWorker(workerID string) *Worker {
	return &Worker{
		workerID: workerID,
	}
}
func (w *Worker) Start(coordinatorAddress string) error {
	conn, err := grpc.Dial(coordinatorAddress, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("did not connect: %v", err)
	}
	defer func(conn *grpc.ClientConn) {
		err := conn.Close()
		if err != nil {

		}
	}(conn)

	w.client = proto.NewSchedulerClient(conn)
	log.Printf("Worker %s connected to %s", w.workerID, coordinatorAddress)

	for {
		err := w.processStream()
		if err != nil {
			log.Printf("Stream disconnected: %v. Retrying in 5s...", err)
			time.Sleep(5 * time.Second)
		}

	}
}
func (w *Worker) processStream() error {
	ctx := context.Background()

	// open stream
	stream, err := w.client.ConnectWorker(ctx, &proto.WorkerConnectRequest{
		WorkerId: w.workerID,
		CpuCores: 4, // Just an example
	})
	if err != nil {
		return err
	}
	fmt.Printf("Waiting for tasks")

	// Listen for tasks coming from the server
	for {
		task, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		log.Printf("Received Task: %s (Type: %s)", task.TaskId, task.TaskType)
		time.Sleep(8 * time.Second)

		_, err = w.client.ReportTaskStatus(ctx, &proto.TaskStatusRequest{
			TaskId:   task.TaskId,
			WorkerId: w.workerID,
			Status:   proto.TaskStatusRequest_COMPLETED,
		})
		if err != nil {
			return err
		} else {
			log.Printf("Task completed successfully: %s", task.TaskId)
		}

	}
}
