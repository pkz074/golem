# Golem: Distributed Task Scheduler & Observability Platform

![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?style=flat&logo=go)
![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?style=flat&logo=docker)
![Prometheus](https://img.shields.io/badge/Prometheus-Monitoring-E6522C?style=flat&logo=prometheus)
![Grafana](https://img.shields.io/badge/Grafana-Visualization-F46800?style=flat&logo=grafana)

**Golem** is a high-performance, fault-tolerant distributed task scheduler built in Go. It uses **Hexagonal Architecture** for clean decoupling, **gRPC Streaming** for low-latency communication, and includes a full **Observability Stack** (Prometheus & Grafana) for real-time system monitoring.

## 🚀 Key Features

* **Distributed Architecture:** Multiple workers connect dynamically via gRPC to process tasks in parallel.
* **Real-time Observability:** Built-in instrumentation tracks task throughput, latency, and system health.
* **Fault Tolerance:** Implements `SKIP LOCKED` for atomic task distribution and automatic retries on worker failure.
* **gRPC Streaming:** Bidirectional streaming allows the Coordinator to push tasks to Workers instantly.
* **Infrastructure as Code:** Entire stack (DB, App, Monitoring) orchestrates via Docker Compose.

## 🛠️ Tech Stack

* **Core:** Go (Golang) 1.25+
* **Communication:** gRPC / Protobuf
* **Persistence:** PostgreSQL (pgx driver)
* **Monitoring:** Prometheus (Metrics Scraper)
* **Visualization:** Grafana (Dashboards)
* **Architecture:** Hexagonal (Ports & Adapters)

## ⚡ Quick Start

### 1. Launch the Infrastructure
Start the Coordinator, Database, Prometheus, and Grafana:
```bash
docker-compose -f deploy/docker-compose.yml up --build
