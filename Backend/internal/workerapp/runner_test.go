package workerapp

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"pay-langgan/internal/services/platformbilling"
	"pay-langgan/internal/services/retention"
	"pay-langgan/internal/worker"
)

// memLocker is an in-memory advisory lock: one holder per key. It records
// every key that was asked for.
type memLocker struct {
	mu    sync.Mutex
	held  map[int64]bool
	asked []int64
}

func newLocker() *memLocker { return &memLocker{held: map[int64]bool{}} }

func (l *memLocker) TryAdvisoryLock(_ context.Context, key int64) (func(), bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asked = append(l.asked, key)
	if l.held[key] {
		return nil, false, nil
	}
	l.held[key] = true
	return func() {
		l.mu.Lock()
		delete(l.held, key)
		l.mu.Unlock()
	}, true, nil
}

// fakeFactory builds jobs that record their runs.
type fakeFactory struct {
	mu       sync.Mutex
	runs     []string
	settings map[string]Settings
	result   map[string][]any
	err      map[string]error
	ran      chan string
}

func (f *fakeFactory) Job(name string, s Settings, opts Options) (worker.Job, error) {
	f.mu.Lock()
	if f.settings == nil {
		f.settings = map[string]Settings{}
	}
	f.settings[name] = s
	f.mu.Unlock()
	job := worker.Job{Name: name, Interval: time.Hour, Timeout: time.Second, Run: func(ctx context.Context) ([]any, error) {
		f.mu.Lock()
		f.runs = append(f.runs, name)
		f.mu.Unlock()
		if f.ran != nil {
			f.ran <- name
		}
		return f.result[name], f.err[name]
	}}
	if opts.Once {
		job = failOnCount(job, "failures")
	}
	return job, nil
}

func discard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func onceOptions(jobs ...string) Options {
	opts := Options{Jobs: jobs, Once: true, MaxOpenConns: 10, Settings: map[string]Settings{}}
	for _, name := range jobs {
		opts.Settings[name] = testDefaults().Settings[name]
	}
	return opts
}

func TestExecuteOnceRunsOnlySelectedJobsInOrder(t *testing.T) {
	factory := &fakeFactory{}
	jobs, _ := ParseJobs("platform,renewal")
	if err := Execute(context.Background(), discard(), onceOptions(jobs...), newLocker(), factory); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(factory.runs, []string{JobRenewal, JobPlatform}) {
		t.Fatalf("runs = %v", factory.runs)
	}
	if _, built := factory.settings[JobEmail]; built {
		t.Fatal("an unselected job must not be built")
	}
	if factory.settings[JobRenewal].Limit != 100 {
		t.Fatalf("settings not passed to the factory: %+v", factory.settings)
	}
}

func TestExecuteWrapsSchedulingJobsInTheirLocks(t *testing.T) {
	locker := newLocker()
	if err := Execute(context.Background(), discard(), onceOptions(AllJobs...), locker, &fakeFactory{}); err != nil {
		t.Fatal(err)
	}
	// email takes its own lock for reminders only, inside the job.
	want := []int64{worker.LockRenewal, worker.LockPayments, worker.LockPlatformBilling, worker.LockRetention}
	if !reflect.DeepEqual(locker.asked, want) {
		t.Fatalf("locks asked = %x, want %x", locker.asked, want)
	}
	if len(locker.held) != 0 {
		t.Fatal("locks must be released after each run")
	}
}

func TestExecuteOnceSkipsJobHeldByAnotherReplica(t *testing.T) {
	locker := newLocker()
	release, _, _ := locker.TryAdvisoryLock(context.Background(), worker.LockPayments)
	defer release()
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	factory := &fakeFactory{}
	if err := Execute(context.Background(), logger, onceOptions(JobEmail, JobPayments), locker, factory); err != nil {
		t.Fatalf("a locked job is not a failure: %v", err)
	}
	if !reflect.DeepEqual(factory.runs, []string{JobEmail}) {
		t.Fatalf("payments must be skipped while locked, runs = %v", factory.runs)
	}
	if !strings.Contains(logs.String(), "worker_job_skipped") || !strings.Contains(logs.String(), "job=payments") {
		t.Fatalf("skip not reported: %s", logs.String())
	}
}

func TestExecuteOnceReportsFailuresAndKeepsGoing(t *testing.T) {
	factory := &fakeFactory{
		err:    map[string]error{JobRenewal: errors.New("db down")},
		result: map[string][]any{JobPayments: {"webhooks_processed", 3, "failures", 2}},
	}
	err := Execute(context.Background(), discard(), onceOptions(AllJobs...), newLocker(), factory)
	if err == nil || !strings.Contains(err.Error(), "renewal: db down") || !strings.Contains(err.Error(), "payments: batch has 2 failures") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "email") || strings.Contains(err.Error(), "platform") {
		t.Fatalf("healthy jobs reported as failed: %v", err)
	}
	if !reflect.DeepEqual(factory.runs, AllJobs) {
		t.Fatalf("a failing job must not stop the others, runs = %v", factory.runs)
	}
}

func TestExecuteLoopRunsSelectedJobsUntilCancelled(t *testing.T) {
	factory := &fakeFactory{ran: make(chan string, 8)}
	opts := onceOptions(JobEmail, JobPlatform)
	opts.Once = false
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Execute(ctx, discard(), opts, newLocker(), factory) }()
	seen := map[string]bool{}
	for len(seen) < 2 {
		select {
		case name := <-factory.ran:
			seen[name] = true
		case <-time.After(2 * time.Second):
			t.Fatalf("jobs did not start, seen %v", seen)
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop")
	}
	if !seen[JobEmail] || !seen[JobPlatform] || len(seen) != 2 {
		t.Fatalf("seen = %v", seen)
	}
}

func TestExecuteValidatesOptions(t *testing.T) {
	opts := onceOptions(AllJobs...)
	opts.Once, opts.MaxOpenConns = false, 5
	if err := Execute(context.Background(), discard(), opts, newLocker(), &fakeFactory{}); err == nil {
		t.Fatal("four looping jobs need at least eight connections")
	}
}

func TestFailOnCount(t *testing.T) {
	job := failOnCount(worker.Job{Name: "x", Run: func(context.Context) ([]any, error) {
		return []any{"failures", 0, "other", 5}, nil
	}}, "failures")
	if _, err := job.Run(context.Background()); err != nil {
		t.Fatalf("zero failures: %v", err)
	}
	idle := failOnCount(worker.Job{Name: "x", Run: func(context.Context) ([]any, error) {
		return []any{"failures", 0}, worker.ErrIdle
	}}, "failures")
	if _, err := idle.Run(context.Background()); !errors.Is(err, worker.ErrIdle) {
		t.Fatalf("idle must stay idle: %v", err)
	}
}

type platformStub struct {
	result platformbilling.BatchResult
	limit  int
}

func (p *platformStub) RunOnce(_ context.Context, limit int) (platformbilling.BatchResult, error) {
	p.limit = limit
	return p.result, nil
}

func TestPlatformJob(t *testing.T) {
	stub := &platformStub{}
	job, err := PlatformJob(stub, Settings{Interval: time.Minute, Timeout: time.Minute, Limit: 25})
	if err != nil || job.Name != JobPlatform {
		t.Fatal(err)
	}
	if _, err := job.Run(context.Background()); !errors.Is(err, worker.ErrIdle) || stub.limit != 25 {
		t.Fatalf("empty batch should be idle: %v limit=%d", err, stub.limit)
	}
	stub.result = platformbilling.BatchResult{StuckCharges: 1, Failures: 1}
	attrs, err := failOnCount(job, "failures").Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "1 failures") {
		t.Fatalf("one-off platform run must fail on failures: %v %v", attrs, err)
	}
	if _, err := PlatformJob(stub, Settings{Interval: time.Minute, Timeout: time.Minute, Limit: 0}); err == nil {
		t.Fatal("limit 0 must be rejected")
	}
}

type recoverStub struct{ calls []string }

func (r *recoverStub) RecoverAutopay(_ context.Context, id, req string) error {
	r.calls = append(r.calls, "autopay:"+id+":"+req)
	return nil
}
func (r *recoverStub) RetryWebhook(_ context.Context, id string) error {
	r.calls = append(r.calls, "webhook:"+id)
	return nil
}
func (r *recoverStub) RecoverCheckout(_ context.Context, id, session string) error {
	r.calls = append(r.calls, "checkout:"+id+":"+session)
	return nil
}

func TestRecoverPaymentSubcommand(t *testing.T) {
	id := "0f8fad5b-d9cb-469f-a165-70867728950e"
	cases := map[string][]string{
		"checkout:" + id + ":sess_1": {"-recover-checkout=" + id, "-session-id=sess_1"},
		"webhook:" + id:              {"-retry-event=" + id},
		"autopay:" + id + ":pr_1":    {"-recover-autopay=" + id, "-request-id=pr_1", "-timeout=10s"},
	}
	for want, args := range cases {
		fs := flag.NewFlagSet(RecoverCommand, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		recovery, err := ParseRecovery(args, fs)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		stub := &recoverStub{}
		if err := recovery.Run(context.Background(), stub); err != nil || !reflect.DeepEqual(stub.calls, []string{want}) {
			t.Fatalf("%v: calls %v err %v", args, stub.calls, err)
		}
	}
	for _, args := range [][]string{nil, {"-timeout=1s"}, {"-retry-event=" + id, "-timeout=0s"}, {"-retry-event=" + id, "x"}} {
		fs := flag.NewFlagSet(RecoverCommand, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		if _, err := ParseRecovery(args, fs); err == nil {
			t.Errorf("expected an error for %v", args)
		}
	}
}

type retentionStub struct {
	at    time.Time
	batch int
	err   error
}

func (r *retentionStub) Run(_ context.Context, now time.Time, batch int) (retention.Result, error) {
	r.at, r.batch = now, batch
	return retention.Result{HTMLCleared: 3, WebhookEventsDeleted: 1}, r.err
}

func TestRetentionJob(t *testing.T) {
	stub := &retentionStub{}
	clock := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	job, err := RetentionJob(stub, Settings{Interval: 24 * time.Hour, Timeout: 30 * time.Minute, Limit: 250}, func() time.Time { return clock })
	if err != nil || job.Name != JobRetention || job.Interval != 24*time.Hour || job.Timeout != 30*time.Minute {
		t.Fatalf("job = %+v %v", job, err)
	}
	attrs, err := job.Run(context.Background())
	if err != nil || !stub.at.Equal(clock) || stub.batch != 250 {
		t.Fatalf("run: %v at=%v batch=%d", err, stub.at, stub.batch)
	}
	if !reflect.DeepEqual(attrs, []any{"html_cleared", int64(3), "deliveries_deleted", int64(0), "webhook_logs_deleted", int64(0), "webhook_events_deleted", int64(1), "sessions_deleted", int64(0)}) {
		t.Fatalf("attrs = %v", attrs)
	}
	stub.err = errors.New("statement timeout")
	if _, err := job.Run(context.Background()); err == nil {
		t.Fatal("errors must reach the loop")
	}
	if _, err := RetentionJob(stub, Settings{Interval: time.Hour, Timeout: time.Minute, Limit: 0}, time.Now); err == nil {
		t.Fatal("limit 0 must be rejected")
	}
}
