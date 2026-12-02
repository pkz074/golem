package main

import (
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/pkz074/golem/internal/worker"
)

func main() {

	workerID := "worker-" + uuid.New().String()[:8]

	app := worker.NewWorker(workerID)
	if value := os.Getenv("GOLEM_TASK_DURATION"); value != "" {
		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			log.Fatalf("GOLEM_TASK_DURATION must be a positive duration: %q", value)
		}
		app.SetTaskDuration(duration)
	}
	coordinatorAddr := "localhost:50051"

	if os.Getenv("COORDINATOR_HOST") != "" {
		coordinatorAddr = os.Getenv("COORDINATOR_HOST") + ":50051"
	}

	log.Printf("Starting worker %s...", workerID)
	if err := app.Start(coordinatorAddr); err != nil {
		log.Fatal(err)
	}
}
