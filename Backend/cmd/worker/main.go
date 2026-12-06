package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/services/billing"
	"pay-langgan/internal/worker"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("billing_worker_startup_failed", "error", err.Error())
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg := config.Load()
	schedule, err := config.LoadBillingWorker()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := database.NewWorker(cfg.DBHost, cfg.DBPort, cfg.RLSWorkerDBUser, cfg.RLSWorkerDBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		return err
	}
	defer db.Close()
	scheduler, err := billing.NewScheduler(billing.NewRenewalService(db), logger, schedule.Interval, schedule.Timeout, schedule.Limit)
	if err != nil {
		return err
	}
	// Replicas share one advisory lock: only one renews per round.
	worker.Loop(ctx, logger, worker.Exclusive(db, worker.LockRenewal, scheduler.Job()))
	return nil
}
