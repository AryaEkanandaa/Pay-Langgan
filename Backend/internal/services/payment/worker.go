package payment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"pay-langgan/internal/worker"
)

type MaintenanceRunner interface {
	RunMaintenance(context.Context, int) (MaintenanceResult, error)
}

type Worker struct {
	runner   MaintenanceRunner
	logger   *slog.Logger
	interval time.Duration
	timeout  time.Duration
	limit    int
}

func NewWorker(runner MaintenanceRunner, logger *slog.Logger, interval, timeout time.Duration, limit int) (*Worker, error) {
	if runner == nil || logger == nil || interval <= 0 || timeout <= 0 || limit < 1 || limit > 1000 {
		return nil, fmt.Errorf("payment worker requires runner, logger, positive durations and limit 1..1000")
	}
	return &Worker{runner: runner, logger: logger, interval: interval, timeout: timeout, limit: limit}, nil
}

// errMaintenanceFailed replaces the underlying error in logs: provider errors
// may carry response bodies, tokens or SDK keys.
var errMaintenanceFailed = errors.New("payment maintenance batch failed")

// Job describes payment maintenance for the shared worker loop.
func (w *Worker) Job() worker.Job {
	return worker.Job{Name: "payments", Interval: w.interval, Timeout: w.timeout, Run: func(ctx context.Context) ([]any, error) {
		result, err := w.runner.RunMaintenance(ctx, w.limit)
		attrs := []any{"webhooks_processed", result.WebhooksProcessed,
			"autopay_started", result.AutopayStarted, "autopay_checked", result.AutopayChecked,
			"sessions_checked", result.SessionsChecked, "review_required", result.ReviewRequired,
			"failures", result.Failures}
		if err != nil {
			return attrs, errMaintenanceFailed
		}
		return attrs, nil
	}}
}

func (w *Worker) Run(ctx context.Context) {
	worker.Loop(ctx, w.logger, w.Job())
}
