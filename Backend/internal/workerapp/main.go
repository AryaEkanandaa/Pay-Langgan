package workerapp

import (
	"context"
	"flag"
	"io"
	"log/slog"
	"os"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/worker"
)

// RecoverCommand is the operator subcommand for manual payment recovery:
// worker recover-payment -retry-event=ID | -recover-checkout=ID [-session-id=..] |
// -recover-autopay=ID -request-id=..
const RecoverCommand = "recover-payment"

// DefaultsFrom turns the worker configuration (WORKER_* variables, already
// checked by ValidateWorker) into the settings flags may override.
func DefaultsFrom(w config.Worker) Defaults {
	w = w.Effective()
	settings := func(j config.WorkerJob) Settings {
		return Settings{Interval: j.Interval, Timeout: j.Timeout, Limit: j.Limit}
	}
	return Defaults{MaxOpenConns: w.MaxOpenConns, Settings: map[string]Settings{
		JobRenewal:   settings(w.Renewal),
		JobEmail:     settings(w.Email),
		JobPayments:  settings(w.Payments),
		JobPlatform:  settings(w.Platform),
		JobRetention: settings(w.Retention),
	}}
}

// Main runs the worker command line. args excludes the program name.
func Main(args []string, preset Preset) error {
	return runMain(args, preset, os.Stderr)
}

func runMain(args []string, preset Preset, output io.Writer) error {
	if preset.Jobs == "" && len(args) > 0 && args[0] == RecoverCommand {
		fs := flag.NewFlagSet(RecoverCommand, flag.ContinueOnError)
		fs.SetOutput(output)
		recovery, err := ParseRecovery(args[1:], fs)
		if err != nil {
			return err
		}
		return runRecovery(recovery)
	}
	cfg := config.Load()
	opts, recovery, err := Parse(args, preset, DefaultsFrom(cfg.Worker), output)
	if err != nil {
		return err
	}
	if recovery.active() {
		return runRecovery(recovery)
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	warnings, err := cfg.ValidateWorker()
	if err != nil {
		return err
	}
	for _, warning := range warnings {
		logger.Warn("worker_config_warning", "warning", warning)
	}
	// The email queues read their batch size from cfg; apply -limit there.
	cfg.Worker = cfg.Worker.Effective()
	if email, ok := opts.Settings[JobEmail]; ok {
		cfg.Worker.Email.Limit = email.Limit
	}
	ctx, stop := worker.SignalContext(context.Background())
	defer stop()
	db, err := openPool(cfg, opts.MaxOpenConns)
	if err != nil {
		return err
	}
	defer db.Close()
	logger.Info("worker_starting", "jobs", opts.Jobs, "once", opts.Once, "max_open_conns", opts.MaxOpenConns)
	return Execute(ctx, logger, opts, db, &services{cfg: cfg, db: db, logger: logger})
}

// openPool opens the single worker pool shared by every job.
func openPool(cfg *config.Config, maxOpen int) (*database.DB, error) {
	db, err := database.NewWorker(cfg.DBHost, cfg.DBPort, cfg.RLSWorkerDBUser, cfg.RLSWorkerDBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(max(1, maxOpen/4))
	return db, nil
}

func runRecovery(recovery *Recovery) error {
	cfg := config.Load()
	ctx, stop := worker.SignalContext(context.Background())
	defer stop()
	db, err := openPool(cfg, minConnsPerJob)
	if err != nil {
		return err
	}
	defer db.Close()
	svc := &services{cfg: cfg, db: db, logger: slog.New(slog.NewJSONHandler(os.Stdout, nil))}
	checkout, err := svc.checkoutService()
	if err != nil {
		return err
	}
	if err := recovery.Run(ctx, checkout); err != nil {
		return errRecoveryFailed
	}
	return nil
}
