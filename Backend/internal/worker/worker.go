// Package worker runs periodic background jobs with one shared loop: each job
// runs in its own goroutine, never overlaps itself, recovers from panics, logs
// structured results and stops cleanly on SIGINT or SIGTERM.
package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"os/signal"
	"runtime/debug"
	"sync"
	"syscall"
	"time"
)

// Job is one periodic task. Run receives a context bounded by Timeout and
// returns log attributes describing the work done. Returning ErrIdle (or
// wrapping it) means there was nothing to do; such runs are logged at debug
// level so frequent loops do not flood the logs.
type Job struct {
	Name     string
	Interval time.Duration
	Timeout  time.Duration
	Run      func(ctx context.Context) (attrs []any, err error)
	// Quiet logs successful runs at debug level (for loops that run every few
	// seconds). Failures are always logged at error level.
	Quiet bool
	// Jitter adds up to 10% of Interval to each wait so several processes
	// running the same job do not poll in lockstep.
	Jitter bool
}

// ErrIdle reports that a run found nothing to do.
var ErrIdle = errors.New("idle")

// SignalContext returns a context cancelled on SIGINT or SIGTERM.
func SignalContext(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
}

// Validate checks that a job can be scheduled.
func (j Job) Validate() error {
	if j.Name == "" || j.Run == nil || j.Interval <= 0 || j.Timeout <= 0 {
		return fmt.Errorf("worker job %q requires name, run function, positive interval and timeout", j.Name)
	}
	return nil
}

// Run starts every job and blocks until ctx is cancelled and all jobs have
// returned. A job that is running when ctx is cancelled finishes its current
// call (its context is cancelled too); finalising writes inside the job must
// use context.WithoutCancel so completed side effects are still recorded.
func Run(ctx context.Context, logger *slog.Logger, jobs ...Job) error {
	if logger == nil || len(jobs) == 0 {
		return fmt.Errorf("worker requires a logger and at least one job")
	}
	seen := map[string]bool{}
	for _, job := range jobs {
		if err := job.Validate(); err != nil {
			return err
		}
		if seen[job.Name] {
			return fmt.Errorf("duplicate worker job %q", job.Name)
		}
		seen[job.Name] = true
	}
	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Add(1)
		go func(job Job) {
			defer wg.Done()
			Loop(ctx, logger, job)
		}(job)
	}
	wg.Wait()
	return nil
}

// Loop runs one job immediately, then again one interval (plus optional
// jitter) after each run completes, until ctx is cancelled.
func Loop(ctx context.Context, logger *slog.Logger, job Job) {
	logger.Info("worker_job_started", "job", job.Name, "interval", job.Interval.String(), "timeout", job.Timeout.String())
	defer logger.Info("worker_job_stopped", "job", job.Name)
	for ctx.Err() == nil {
		Once(ctx, logger, job)
		if ctx.Err() != nil {
			return
		}
		wait := job.Interval
		if job.Jitter {
			wait = withJitter(wait)
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// Once runs a job a single time with its timeout and logs the outcome. It
// returns the job's error (nil for ErrIdle).
func Once(ctx context.Context, logger *slog.Logger, job Job) (err error) {
	started := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, job.Timeout)
	defer cancel()
	var attrs []any
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				err = fmt.Errorf("panic: %v", recovered)
				logger.Error("worker_job_panic", "job", job.Name, "panic", fmt.Sprint(recovered), "stack", string(debug.Stack()))
			}
		}()
		attrs, err = job.Run(runCtx)
	}()
	fields := append([]any{"job", job.Name, "duration_ms", time.Since(started).Milliseconds()}, attrs...)
	switch {
	case errors.Is(err, ErrIdle):
		logger.Debug("worker_job_idle", fields...)
		return nil
	case err != nil && ctx.Err() != nil:
		logger.Info("worker_job_interrupted", append(fields, "error", err.Error())...)
	case err != nil:
		logger.Error("worker_job_failed", append(fields, "error", err.Error())...)
	case job.Quiet:
		logger.Debug("worker_job_completed", fields...)
	default:
		logger.Info("worker_job_completed", fields...)
	}
	return err
}

func withJitter(interval time.Duration) time.Duration {
	if interval < 10*time.Millisecond {
		return interval
	}
	return interval + time.Duration(rand.Int64N(int64(interval)/10+1))
}
