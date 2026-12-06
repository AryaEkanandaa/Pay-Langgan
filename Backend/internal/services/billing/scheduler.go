package billing

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"pay-langgan/internal/worker"
)

type RenewalRunner interface {
	Run(context.Context, time.Time, int) (RenewalResult, error)
}

type Scheduler struct {
	runner   RenewalRunner
	logger   *slog.Logger
	interval time.Duration
	timeout  time.Duration
	limit    int
	// cutoff, when set, replaces the run's start time as the renewal cutoff
	// (operator back-fill with -at).
	cutoff time.Time
}

func NewScheduler(runner RenewalRunner, logger *slog.Logger, interval, timeout time.Duration, limit int) (*Scheduler, error) {
	if runner == nil || logger == nil || interval <= 0 || timeout <= 0 || limit < 1 || limit > 10000 {
		return nil, fmt.Errorf("scheduler requires runner, logger, positive interval/timeout, and limit 1..10000")
	}
	return &Scheduler{runner: runner, logger: logger, interval: interval, timeout: timeout, limit: limit}, nil
}

// SetCutoff makes every run use at as the renewal cutoff instead of the run's
// start time. Used by one-off runs that bill up to a given moment.
func (s *Scheduler) SetCutoff(at time.Time) { s.cutoff = at.UTC() }

// Job describes the renewal batch for the shared worker loop. Each run uses
// its start time as the renewal cutoff unless SetCutoff fixed one.
func (s *Scheduler) Job() worker.Job {
	return worker.Job{Name: "renewal", Interval: s.interval, Timeout: s.timeout, Run: func(ctx context.Context) ([]any, error) {
		start := time.Now().UTC()
		if !s.cutoff.IsZero() {
			start = s.cutoff
		}
		result, err := s.runner.Run(ctx, start, s.limit)
		attrs := []any{"cutoff", start, "invoices_created", result.InvoicesCreated, "legacy_skipped", result.LegacySkipped, "failure_count", len(result.Failures)}
		for _, failure := range result.Failures {
			s.logger.Error("billing_subscription_failed", "subscription_id", failure.SubscriptionID, "error", failure.Error)
		}
		if err == nil && len(result.Failures) > 0 {
			s.logger.Warn("billing_batch_partial", attrs...)
		}
		return attrs, err
	}}
}

// Run starts immediately and waits one interval AFTER each batch completes.
// A single scheduler never overlaps batches; database locks protect other workers.
func (s *Scheduler) Run(ctx context.Context) {
	worker.Loop(ctx, s.logger, s.Job())
}
