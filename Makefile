.PHONY: proto run-coordinator run-worker

proto:
	protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    api/proto/scheduler.proto

run-coordinator:
	go run cmd/coordinator/main.go

run-worker:
	go run cmd/worker/main.go

docker-up:
	docker-compose -f deploy/docker-compose.yml up --build