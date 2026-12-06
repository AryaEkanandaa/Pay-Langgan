package workerapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"pay-langgan/internal/worker"
)

// Factory builds the worker job for a name. Jobs are built only when
// selected, so a process running -jobs=email needs no payment gateway
// configuration. In a one-off run (opts.Once) a job must return an error when
// its batch reported failures, so the exit status shows them.
type Factory interface {
	Job(name string, settings Settings, opts Options) (worker.Job, error)
}

// lockKeys are the advisory locks that keep a job to one replica at a time.
// The email job takes its own lock for queueing reminders only; its queues are
// claimed with SKIP LOCKED and run on every replica.
var lockKeys = map[string]int64{
	JobRenewal:   worker.LockRenewal,
	JobPayments:  worker.LockPayments,
	JobPlatform:  worker.LockPlatformBilling,
	JobRetention: worker.LockRetention,
}

// Jobs builds the selected jobs, each wrapped in its advisory lock.
func Jobs(opts Options, locker worker.Locker, factory Factory) ([]worker.Job, error) {
	if locker == nil || factory == nil {
		return nil, fmt.Errorf("worker requires a locker and a job factory")
	}
	jobs := make([]worker.Job, 0, len(opts.Jobs))
	for _, name := range opts.Jobs {
		job, err := factory.Job(name, opts.Settings[name], opts)
		if err != nil {
			return nil, fmt.Errorf("job %s: %w", name, err)
		}
		if job.Name != name {
			return nil, fmt.Errorf("job %s: factory returned job %q", name, job.Name)
		}
		if key, ok := lockKeys[name]; ok {
			job = worker.Exclusive(locker, key, job)
		}
		jobs = append(jobs, job)
	}
	return jobs, nil
}

// Execute runs the selected jobs until ctx is cancelled, or once each (in
// AllJobs order) when opts.Once is set.
func Execute(ctx context.Context, logger *slog.Logger, opts Options, locker worker.Locker, factory Factory) error {
	if err := opts.Validate(); err != nil {
		return err
	}
	jobs, err := Jobs(opts, locker, factory)
	if err != nil {
		return err
	}
	if !opts.Once {
		return worker.Run(ctx, logger, jobs...)
	}
	var errs []error
	for _, job := range jobs {
		if ctx.Err() != nil {
			break
		}
		if err := runOnce(ctx, logger, job); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", job.Name, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return ctx.Err()
}

// runOnce runs a job a single time. A run skipped because another replica
// holds the job's lock is reported at info level and is not a failure.
func runOnce(ctx context.Context, logger *slog.Logger, job worker.Job) error {
	// A one-off run always reports its outcome, even for quiet polling jobs.
	job.Quiet = false
	locked := false
	run := job.Run
	job.Run = func(ctx context.Context) ([]any, error) {
		attrs, err := run(ctx)
		locked = errors.Is(err, worker.ErrLocked)
		return attrs, err
	}
	err := worker.Once(ctx, logger, job)
	if locked {
		logger.Info("worker_job_skipped", "job", job.Name, "reason", "another worker holds the job lock; nothing done")
	}
	return err
}

// failOnCount makes a one-off run fail when the batch reported failures in
// the integer log attribute key (the loop keeps going and only logs them).
func failOnCount(job worker.Job, key string) worker.Job {
	run := job.Run
	job.Run = func(ctx context.Context) ([]any, error) {
		attrs, err := run(ctx)
		if err != nil {
			return attrs, err
		}
		for i := 0; i+1 < len(attrs); i += 2 {
			if name, _ := attrs[i].(string); name == key {
				if n, _ := attrs[i+1].(int); n > 0 {
					return attrs, fmt.Errorf("batch has %d failures", n)
				}
			}
		}
		return attrs, nil
	}
	return job
}
