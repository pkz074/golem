package main

import (
	"log"
	"os"

	"github.com/google/uuid"
	"github.com/pkz074/golem/internal/worker"
)

func main() {

	workerID := "worker-" + uuid.New().String()[:8]

	app := worker.NewWorker(workerID)
	coordinatorAddr := "localhost:50051"

	if os.Getenv("COORDINATOR_HOST") != "" {
		coordinatorAddr = os.Getenv("COORDINATOR_HOST") + ":50051"
	}

	log.Printf("Starting worker %s...", workerID)
	if err := app.Start(coordinatorAddr); err != nil {
		log.Fatal(err)
	}
}
