package main

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	pb "github.com/pkz074/golem/api/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type event struct {
	Process string
	Line    string
	At      time.Time
}

type process struct {
	cmd  *exec.Cmd
	done chan error
}

type harness struct {
	mu     sync.Mutex
	events []event
	output *json.Encoder
	db     *sql.DB
	client pb.SchedulerClient
	bin    string
}

func (h *harness) start(name, binary string) *process {
	cmd := exec.Command(filepath.Join(h.bin, binary))
	reader, err := cmd.StderrPipe()
	check(err)
	stdout, err := cmd.StdoutPipe()
	check(err)
	check(cmd.Start())
	p := &process{cmd: cmd, done: make(chan error, 1)}
	var logs sync.WaitGroup
	for _, stream := range []io.Reader{reader, stdout} {
		logs.Add(1)
		go func(stream io.Reader) {
			defer logs.Done()
			scanner := bufio.NewScanner(stream)
			for scanner.Scan() {
				h.mu.Lock()
				e := event{name, scanner.Text(), time.Now()}
				h.events = append(h.events, e)
				check(h.output.Encode(map[string]any{"worker_or_coordinator_log": e}))
				h.mu.Unlock()
			}
		}(stream)
	}
	go func() { logs.Wait(); p.done <- cmd.Wait() }()
	return p
}

func (p *process) stop() {
	_ = p.cmd.Process.Kill()
	<-p.done
}

func (h *harness) encode(value any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	check(h.output.Encode(value))
}

type task struct {
	Label          string
	ID             string
	Status         string
	WorkerID       string
	Submission     time.Time
	Acknowledged   time.Time
	AcknowledgedID string
	Attempt        int
	Starts         []time.Time
	Completions    []time.Time
	StartProcesses []string
}

func (h *harness) submit(label string) task {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	at := time.Now()
	reply, err := h.client.SubmitTask(ctx, &pb.SubmitTaskRequest{Type: "benchmark", Payload: []byte(label)})
	check(err)
	if reply.Status != "QUEUED" {
		log.Fatal(reply)
	}
	return task{Label: label, Submission: at, Acknowledged: time.Now(), AcknowledgedID: reply.TaskId}
}

func (h *harness) inspect(item task) task {
	err := h.db.QueryRow("SELECT id,status,coalesce(worker_id,''),attempt FROM tasks WHERE payload = $1", []byte(item.Label)).Scan(&item.ID, &item.Status, &item.WorkerID, &item.Attempt)
	check(err)
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.events {
		if strings.Contains(e.Line, "Received Task: "+item.ID) {
			item.Starts = append(item.Starts, e.At)
			item.StartProcesses = append(item.StartProcesses, e.Process)
		}
		if strings.Contains(e.Line, "Task completed successfully: "+item.ID) {
			item.Completions = append(item.Completions, e.At)
		}
	}
	return item
}

func (h *harness) snapshot(label string) {
	rows, err := h.db.Query(`SELECT coalesce(wait_event_type,'none'),coalesce(wait_event,'none'), state,count(*)
	    FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid()
	    GROUP BY 1,2,3 ORDER BY 1,2,3`)
	check(err)
	defer rows.Close()
	for rows.Next() {
		var kind, name, state string
		var count int
		check(rows.Scan(&kind, &name, &state, &count))
		h.encode(map[string]any{"pg_wait_sample": label, "at": time.Now(), "type": kind, "event": name, "state": state, "connections": count})
	}
	check(rows.Err())
}

func (h *harness) watch(items []task, until time.Time, name string) []task {
	nextSample := time.Now()
	for {
		var current []task
		allDone := true
		for _, item := range items {
			state := h.inspect(item)
			current = append(current, state)
			allDone = allDone && state.Status == "COMPLETED" && len(state.Completions) > 0
		}
		if allDone || time.Now().After(until) {
			return current
		}
		if time.Now().After(nextSample) {
			h.snapshot(name)
			nextSample = time.Now().Add(200 * time.Millisecond)
		}
		time.Sleep(40 * time.Millisecond)
	}
}

func (h *harness) trial(workers, repeat int) {
	name := fmt.Sprintf("w%02d-r%d", workers, repeat)
	_, err := h.db.Exec("TRUNCATE tasks")
	check(err)
	var running []*process
	for i := range workers {
		running = append(running, h.start(fmt.Sprintf("%s-worker-%02d", name, i), "worker"))
	}
	defer func() {
		for _, p := range running {
			p.stop()
		}
	}()
	time.Sleep(1500 * time.Millisecond)
	var submitted []task
	for i := range workers {
		submitted = append(submitted, h.submit(fmt.Sprintf("%s-task-%02d", name, i)))
	}
	first := submitted[0].Submission
	items := h.watch(submitted, first.Add(21*time.Second), name)
	var completions []time.Time
	for _, item := range items {
		if len(item.Completions) > 0 && item.Status == "COMPLETED" {
			completions = append(completions, item.Completions[0])
		}
	}
	elapsed := time.Since(first)
	if len(completions) == len(items) {
		sort.Slice(completions, func(i, j int) bool { return completions[i].Before(completions[j]) })
		elapsed = completions[len(completions)-1].Sub(first)
	}
	h.encode(map[string]any{"trial": name, "workers": workers, "repeat": repeat, "elapsed_s": elapsed.Seconds(), "completed": len(completions), "tasks": items})
	fmt.Fprintf(os.Stderr, "%s %d/%d completed in %.2fs\n", name, len(completions), workers, elapsed.Seconds())
}

func (h *harness) failure(repeat int, observation time.Duration) {
	name := fmt.Sprintf("failure-%d", repeat)
	_, err := h.db.Exec("TRUNCATE tasks")
	check(err)
	victim := h.start(name+"-victim", "worker")
	defer func() {
		if victim != nil {
			victim.stop()
		}
	}()
	time.Sleep(1500 * time.Millisecond)
	item := h.submit(name + "-interrupted")
	for {
		if len(h.inspect(item).Starts) > 0 {
			break
		}
		if time.Since(item.Submission) > 3*time.Second {
			log.Fatal("worker did not start victim task")
		}
		time.Sleep(10 * time.Millisecond)
	}
	victim.stop()
	victim = nil
	killed := time.Now()
	replacement := h.start(name+"-replacement", "worker")
	defer replacement.stop()
	time.Sleep(time.Second)
	control := h.submit(name + "-control")
	items := h.watch([]task{item, control}, killed.Add(observation), name)
	h.encode(map[string]any{"failure_trial": name, "kill_confirmed": killed, "observation_s": time.Since(killed).Seconds(), "tasks": items})
	fmt.Fprintln(os.Stderr, name, items[0].Status, items[1].Status)
}

func (h *harness) sustained(workers, repeat int, runtime time.Duration) {
	name := fmt.Sprintf("sustained-%s-w%02d-r%d", runtime, workers, repeat)
	_, err := h.db.Exec("TRUNCATE tasks")
	check(err)
	check(os.Setenv("GOLEM_TASK_DURATION", runtime.String()))
	var running []*process
	for i := range workers {
		running = append(running, h.start(fmt.Sprintf("%s-worker-%02d", name, i), "worker"))
	}
	defer func() {
		for _, p := range running {
			p.stop()
		}
	}()
	time.Sleep(900 * time.Millisecond)
	target := float64(workers) * 0.65 / runtime.Seconds()
	if target > 100 {
		target = 100
	}
	interval := time.Duration(float64(time.Second) / target)
	t0 := time.Now()
	window := t0.Add(2 * time.Second)
	end := window.Add(6 * time.Second)
	var items []task
	for at := t0; at.Before(end); at = at.Add(interval) {
		time.Sleep(time.Until(at))
		items = append(items, h.submit(fmt.Sprintf("%s-task-%04d", name, len(items))))
	}
	// Allow the cohort to drain after the measured arrival window.
	time.Sleep(time.Until(end.Add(2*runtime + time.Second)))
	var measured []task
	completedInWindow := 0
	for _, item := range items {
		task := h.inspect(item)
		if !task.Submission.Before(window) && task.Submission.Before(end) {
			measured = append(measured, task)
		}
		if len(task.Completions) > 0 && !task.Completions[0].Before(window) && task.Completions[0].Before(end) {
			completedInWindow++
		}
	}
	h.encode(map[string]any{"sustained": name, "workers": workers, "repeat": repeat,
		"execution_ms": runtime.Milliseconds(), "offered_target_per_s": target, "window_s": 6,
		"window_completed": completedInWindow, "tasks": measured})
	fmt.Fprintf(os.Stderr, "%s %d window completions, %d cohort arrivals\n", name, completedInWindow, len(measured))
}

func main() {
	output, err := os.OpenFile(os.Getenv("GOLEM_RESULTS"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	check(err)
	defer output.Close()
	db, err := sql.Open("pgx", os.Getenv("GOLEM_DSN"))
	check(err)
	defer db.Close()
	h := &harness{output: json.NewEncoder(output), db: db, bin: os.Getenv("BENCH_BIN")}
	coordinator := h.start("coordinator", "coordinator")
	defer coordinator.stop()
	conn, err := grpc.NewClient("127.0.0.1:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	check(err)
	defer conn.Close()
	h.client = pb.NewSchedulerClient(conn)
	time.Sleep(2 * time.Second)
	if os.Getenv("GOLEM_SUITE") == "recovery" {
		for repeat := 1; repeat <= 3; repeat++ {
			h.failure(repeat, 23*time.Second)
		}
		return
	}
	if os.Getenv("GOLEM_SUITE") == "sustained" {
		for _, duration := range []time.Duration{25 * time.Millisecond, 250 * time.Millisecond, 2 * time.Second} {
			for _, workers := range []int{4, 16} {
				for repeat := 1; repeat <= 3; repeat++ {
					h.sustained(workers, repeat, duration)
				}
			}
		}
		return
	}
	for _, workers := range []int{1, 2, 4, 8, 16} {
		for repeat := 0; repeat <= 5; repeat++ {
			h.trial(workers, repeat)
		}
	}
	for repeat := 1; repeat <= 3; repeat++ {
		h.failure(repeat, 17*time.Second)
	}
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
