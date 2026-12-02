package grpc

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/pkz074/golem/api/proto"
	"github.com/pkz074/golem/internal/core/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeScheduler struct {
	scheduler
	task   *domain.Task
	claims int
}

func (s *fakeScheduler) Claim(ctx context.Context, _ string) (*domain.Task, error) {
	s.claims++
	return s.task, ctx.Err()
}

func (s *fakeScheduler) Finish(context.Context, string, string, string, domain.TaskStatus) error {
	return domain.ErrStaleAttempt
}

type workerStream struct {
	proto.Scheduler_ConnectWorkerServer
	ctx  context.Context
	sent []*proto.TaskEvent
}

func (s *workerStream) Context() context.Context { return s.ctx }
func (s *workerStream) Send(event *proto.TaskEvent) error {
	s.sent = append(s.sent, event)
	return nil
}

func TestConnectWorkerSendsOneAttempt(t *testing.T) {
	task := &domain.Task{ID: uuid.NewString(), AttemptToken: uuid.NewString(), Attempt: 2}
	service := &fakeScheduler{task: task}
	stream := &workerStream{ctx: context.Background()}
	handler := NewGRPCHandler(service)
	legacy := &proto.WorkerConnectRequest{WorkerId: "worker-a"}
	if code := status.Code(handler.ConnectWorker(legacy, stream)); code != codes.FailedPrecondition || service.claims != 0 {
		t.Fatalf("legacy worker attempted claim: %v (%d)", code, service.claims)
	}
	legacy.LeaseProtocol = true
	if err := handler.ConnectWorker(legacy, stream); err != nil {
		t.Fatal(err)
	}
	if service.claims != 1 || len(stream.sent) != 1 || stream.sent[0].AttemptToken != task.AttemptToken || stream.sent[0].Attempt != 2 {
		t.Fatalf("unexpected delivery: claims=%d, events=%v", service.claims, stream.sent)
	}
}

func TestConnectWorkerStopsOnDisconnect(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	handler := NewGRPCHandler(&fakeScheduler{})
	err := handler.ConnectWorker(&proto.WorkerConnectRequest{WorkerId: "worker-a", LeaseProtocol: true}, &workerStream{ctx: ctx})
	if status.Code(err) != codes.Canceled {
		t.Fatalf("expected canceled, got %v", err)
	}
}

func TestReportRejectsMissingAndStaleTokens(t *testing.T) {
	handler := NewGRPCHandler(&fakeScheduler{})
	req := &proto.TaskStatusRequest{TaskId: uuid.NewString(), WorkerId: "worker-a", Status: proto.TaskStatusRequest_COMPLETED}
	if _, err := handler.ReportTaskStatus(context.Background(), req); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}
	req.AttemptToken = uuid.NewString()
	if _, err := handler.ReportTaskStatus(context.Background(), req); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("expected failed precondition, got %v", err)
	}
}
