package database_test

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/joho/godotenv"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/worker"
)

// testLockKey is in the job namespace but used by no job, so a worker running
// locally does not disturb the test.
const testLockKey int64 = worker.LockRenewal | 0xFFFF

func replicaPools(t *testing.T) (*database.DB, *database.DB) {
	t.Helper()
	if os.Getenv("BILLING_INTEGRATION") != "1" {
		t.Skip("set BILLING_INTEGRATION=1 for PostgreSQL tests")
	}
	_ = godotenv.Load("../../.env")
	cfg := config.Load()
	open := func() *database.DB {
		db, err := database.New(cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode)
		if err != nil {
			t.Fatal("connect integration database:", err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	return open(), open()
}

// Run with BILLING_INTEGRATION=1. Two replicas (separate pools, so separate
// sessions) start the same job at the same moment: exactly one runs it, the
// other skips the round, and the lock is free again afterwards.
func TestAdvisoryLockRunsJobOnceAcrossReplicasPostgres(t *testing.T) {
	a, b := replicaPools(t)
	ctx := context.Background()
	var runs atomic.Int32
	running, finish := make(chan struct{}), make(chan struct{})
	job := worker.Job{Name: "renewal", Interval: time.Minute, Timeout: time.Minute, Run: func(ctx context.Context) ([]any, error) {
		if runs.Add(1) == 1 {
			close(running)
		}
		<-finish
		return nil, nil
	}}
	results := make(chan error, 2)
	start := make(chan struct{})
	for _, pool := range []*database.DB{a, b} {
		go func(pool *database.DB) {
			<-start
			_, err := worker.Exclusive(pool, testLockKey, job).Run(ctx)
			results <- err
		}(pool)
	}
	close(start)
	<-running
	// The loser returns while the winner still holds the lock.
	select {
	case err := <-results:
		if !errors.Is(err, worker.ErrLocked) {
			t.Fatalf("second replica: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("second replica did not skip")
	}
	close(finish)
	if err := <-results; err != nil {
		t.Fatalf("winning replica: %v", err)
	}
	if runs.Load() != 1 {
		t.Fatalf("job ran %d times", runs.Load())
	}

	// Released: no session holds it, and either replica can take it again.
	var held int
	if err := a.Get(&held, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory'
		AND ((classid::bigint << 32) | objid::bigint) = $1`, testLockKey); err != nil {
		t.Fatal(err)
	}
	if held != 0 {
		t.Fatalf("lock still held by %d sessions", held)
	}
	for round := 0; round < 3; round++ {
		if err := worker.WithLock(ctx, b, testLockKey, func(context.Context) error { return nil }); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
	}
}

// A run whose context is cancelled (shutdown, timeout) still unlocks.
func TestAdvisoryLockReleasedAfterCancelPostgres(t *testing.T) {
	a, b := replicaPools(t)
	ctx, cancel := context.WithCancel(context.Background())
	release, ok, err := a.TryAdvisoryLock(ctx, testLockKey)
	if err != nil || !ok {
		t.Fatalf("lock: %v %v", ok, err)
	}
	if _, ok, err = b.TryAdvisoryLock(context.Background(), testLockKey); err != nil || ok {
		t.Fatalf("second session took a held lock: %v %v", ok, err)
	}
	cancel()
	release()
	again, ok, err := b.TryAdvisoryLock(context.Background(), testLockKey)
	if err != nil || !ok {
		t.Fatalf("lock not released after cancel: %v %v", ok, err)
	}
	again()
}
