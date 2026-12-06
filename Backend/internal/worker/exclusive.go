package worker

import (
	"context"
	"fmt"
)

// Locker takes a PostgreSQL advisory lock without waiting; *database.DB
// implements it. ok is false when another process holds the lock.
type Locker interface {
	TryAdvisoryLock(ctx context.Context, key int64) (release func(), ok bool, err error)
}

// lockNamespace fills the high 32 bits of every job lock key ("PALG"), so the
// keys do not collide with advisory locks taken for other purposes.
const lockNamespace int64 = 0x50414C47 << 32

// Advisory lock keys of the scheduled jobs. One key per job; never reuse or
// renumber a key while an older build may still be running.
const (
	LockRenewal         = lockNamespace | 1
	LockPayments        = lockNamespace | 2
	LockPlatformBilling = lockNamespace | 3
	LockEmailReminders  = lockNamespace | 4
	LockRetention       = lockNamespace | 5
)

// ErrLocked reports that a run was skipped because another process (another
// replica) holds the job's lock. It wraps ErrIdle, so the loop logs it at
// debug level and simply tries again next interval.
var ErrLocked = fmt.Errorf("%w: job lock held by another process", ErrIdle)

// WithLock runs fn only if the advisory lock key is free, holding it until fn
// returns. When another process holds it, fn is not called and ErrLocked is
// returned.
func WithLock(ctx context.Context, locker Locker, key int64, fn func(ctx context.Context) error) error {
	release, ok, err := locker.TryAdvisoryLock(ctx, key)
	if err != nil {
		return err
	}
	if !ok {
		return ErrLocked
	}
	defer release()
	return fn(ctx)
}

// Exclusive returns job so that at most one process runs it at a time: each
// run first takes the advisory lock key, and a run whose lock is held by
// another replica is skipped (logged as idle).
func Exclusive(locker Locker, key int64, job Job) Job {
	run := job.Run
	job.Run = func(ctx context.Context) (attrs []any, err error) {
		err = WithLock(ctx, locker, key, func(ctx context.Context) error {
			var runErr error
			attrs, runErr = run(ctx)
			return runErr
		})
		return attrs, err
	}
	return job
}
