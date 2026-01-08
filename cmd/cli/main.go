package main

import (
	"context"
	"flag"
	"log"
	"time"

	"github.com/pkz074/golem/api/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	// Example: go run cmd/cli/main.go -type="email-blast" -payload="user_ids:1,2,3"
	taskType := flag.String("type", "default-task", "The type of task to run")
	payload := flag.String("payload", "hello world", "The data for the task")
	flag.Parse()

	conn, err := grpc.Dial("localhost:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("did not connect: %v", err)
	}
	defer conn.Close()

	client := proto.NewSchedulerClient(conn)

	// 2. Submit the Task
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	log.Printf("Submitting task: Type=%s, Payload=%s", *taskType, *payload)

	res, err := client.SubmitTask(ctx, &proto.SubmitTaskRequest{
		Type:    *taskType,
		Payload: []byte(*payload),
	})

	if err != nil {
		log.Fatalf("could not submit task: %v", err)
	}

	log.Printf("✅ Success! Task ID: %s | Status: %s", res.TaskId, res.Status)
}
