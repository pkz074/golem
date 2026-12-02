package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pkz074/golem/api/proto"
	"github.com/pkz074/golem/internal/adapters/grpc"
	"github.com/pkz074/golem/internal/adapters/repository/postgres"
	"github.com/pkz074/golem/internal/core/services"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	googleGrpc "google.golang.org/grpc"
)

func main() {

	dbHost := os.Getenv("DB_HOST")
	if dbHost == "" {
		dbHost = "localhost"
	}
	dsn := fmt.Sprintf("host=%s user=user password=password dbname=golem_db port=5432 sslmode=disable", dbHost)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatal(err)
	}
	log.Println("Connected to database")

	// Dependency Injection
	// Repository -> Service -> gRPC Adapter
	taskRepo := postgres.NewTaskRepository(db)
	schedulerService := services.NewLeaseScheduler(taskRepo)
	recoverExpired := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, err := schedulerService.RecoverExpired(ctx)
		return err
	}
	if err := recoverExpired(); err != nil {
		log.Fatalf("initialize task leases (apply migration 002): %v", err)
	}
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			if err := recoverExpired(); err != nil {
				log.Printf("recover task leases: %v", err)
			}
		}
	}()
	grpcHandler := grpc.NewGRPCHandler(schedulerService)

	go func() {

		http.Handle("/metrics", promhttp.Handler())
		log.Println("Metrics listening on :9090")

		if err := http.ListenAndServe(":9090", nil); err != nil {
			log.Fatalf("failed to start metrics server: %v", err)
		}
	}()

	lis, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}
	grpcServer := googleGrpc.NewServer()

	proto.RegisterSchedulerServer(grpcServer, grpcHandler)
	log.Printf("Coordinator running on port 50051...")
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
