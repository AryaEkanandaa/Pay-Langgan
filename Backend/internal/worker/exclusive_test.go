package worker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"
)

// memLocker is an in-memory Locker: one holder per key.
type memLocker struct {
	mu   sync.Mutex
	held map[int64]bool
}

func (l *memLocker) TryAdvisoryLock(_ context.Context, key int64) (func(), bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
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

func TestExclusiveSkipsWhileAnotherRunHoldsTheLock(t *testing.T) {
	locker := &memLocker{held: map[int64]bool{}}
	started, finish := make(chan struct{}), make(chan struct{})
	var runs int
	job := Exclusive(locker, LockRenewal, Job{Name: "renewal", Interval: time.Second, Timeout: time.Second,
		Run: func(context.Context) ([]any, error) {
			runs++
			close(started)
			<-finish
			return []any{"done", true}, nil
		}})
	var first error
	done := make(chan struct{})
	go func() { _, first = job.Run(context.Background()); close(done) }()
	<-started
	if _, err := job.Run(context.Background()); !errors.Is(err, ErrLocked) || !errors.Is(err, ErrIdle) {
		t.Fatalf("second run while locked: %v", err)
	}
	close(finish)
	<-done
	if first != nil || runs != 1 {
		t.Fatalf("first run: %v runs=%d", first, runs)
	}
	// The lock is released after the run; a skipped run logs nothing at info.
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
	release, ok, _ := locker.TryAdvisoryLock(context.Background(), LockRenewal)
	if !ok {
		t.Fatal("lock not released after the run")
	}
	if err := Once(context.Background(), logger, job); err != nil || logs.Len() != 0 {
		t.Fatalf("locked run: %v %s", err, logs.String())
	}
	release()
}

func TestLockKeysAreDistinct(t *testing.T) {
	seen := map[int64]bool{}
	for _, key := range []int64{LockRenewal, LockPayments, LockPlatformBilling, LockEmailReminders, LockRetention} {
		if seen[key] || key>>32 != lockNamespace>>32 {
			t.Fatalf("lock key %x reused or outside the namespace", key)
		}
		seen[key] = true
	}
}
