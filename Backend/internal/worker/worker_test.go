package worker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestOnceRecoversPanicAndLogsError(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	err := Once(context.Background(), logger, Job{Name: "boom", Interval: time.Second, Timeout: time.Second,
		Run: func(context.Context) ([]any, error) { panic("kaput") }})
	if err == nil || !strings.Contains(logs.String(), "worker_job_panic") || !strings.Contains(logs.String(), "worker_job_failed") {
		t.Fatalf("panic not reported: err=%v logs=%s", err, logs.String())
	}
}

func TestOnceIdleAndQuietUseDebugLevel(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := Once(context.Background(), logger, Job{Name: "idle", Interval: time.Second, Timeout: time.Second,
		Run: func(context.Context) ([]any, error) { return nil, ErrIdle }}); err != nil {
		t.Fatal(err)
	}
	if err := Once(context.Background(), logger, Job{Name: "quiet", Quiet: true, Interval: time.Second, Timeout: time.Second,
		Run: func(context.Context) ([]any, error) { return []any{"sent", 1}, nil }}); err != nil {
		t.Fatal(err)
	}
	if logs.Len() != 0 {
		t.Fatalf("idle or quiet run logged at info: %s", logs.String())
	}
}

func TestRunValidatesJobs(t *testing.T) {
	ok := Job{Name: "a", Interval: time.Second, Timeout: time.Second, Run: func(context.Context) ([]any, error) { return nil, nil }}
	if Run(context.Background(), slog.Default()) == nil {
		t.Fatal("empty job list accepted")
	}
	if Run(context.Background(), slog.Default(), ok, ok) == nil {
		t.Fatal("duplicate job accepted")
	}
	bad := ok
	bad.Timeout = 0
	if Run(context.Background(), slog.Default(), bad) == nil {
		t.Fatal("invalid job accepted")
	}
}

func TestRunStopsAllJobsOnCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		var a, b atomic.Int32
		job := func(name string, counter *atomic.Int32) Job {
			return Job{Name: name, Interval: time.Second, Timeout: time.Second, Run: func(context.Context) ([]any, error) {
				if counter.Add(1) == 3 && name == "a" {
					cancel()
				}
				return nil, nil
			}}
		}
		if err := Run(ctx, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), job("a", &a), job("b", &b)); err != nil {
			t.Fatal(err)
		}
		if a.Load() != 3 || b.Load() < 2 {
			t.Fatalf("runs a=%d b=%d", a.Load(), b.Load())
		}
	})
}

func TestOnceAppliesTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		err := Once(context.Background(), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), Job{Name: "slow", Interval: time.Second, Timeout: 2 * time.Second,
			Run: func(ctx context.Context) ([]any, error) { <-ctx.Done(); return nil, ctx.Err() }})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestJitterStaysWithinTenPercent(t *testing.T) {
	for i := 0; i < 100; i++ {
		if d := withJitter(time.Second); d < time.Second || d > 1100*time.Millisecond {
			t.Fatalf("jitter %v out of range", d)
		}
	}
}
