# Golem: Distributed Task Scheduler

A high-performance distributed task scheduler built in Go using **gRPC** for communication and **Postgres** for persistence. Designed with **Hexagonal Architecture** to ensure clean separation of concerns.

## 🚀 Key Features

* **Distributed Architecture:** Multiple workers can connect dynamically to process tasks in parallel.
* **gRPC Streaming:** Uses bidirectional streaming for real-time task distribution (low latency).
* **Fault Tolerance:** Tasks are locked (`SKIP LOCKED`) to prevent duplicate processing and retried on failure.
* **Scalable:** Easily scale workers horizontally using Docker Compose.

## 🛠️ Tech Stack

* **Language:** Go (1.25+)
* **Communication:** gRPC / Protobuf
* **Database:** PostgreSQL (with `pgx` driver)
* **Architecture:** Hexagonal (Ports & Adapters)
* **Infrastructure:** Docker & Docker Compose

## ⚡ How to Run

### 1. Start the System
Run the entire stack (Database, Coordinator, and Worker) with Docker:
```bash
docker-compose -f deploy/docker-compose.yml up --build
```

### 2. Scale Workers
Want more processing power? Scale up to 5 workers instantly:

```docker-compose -f deploy/docker-compose.yml up -d --scale worker=5```
### 3. Submit a Job
Use the CLI tool to send a task to the cluster:

```go run cmd/cli/main.go -type="video-processing" -payload="file_123.mp4"```

