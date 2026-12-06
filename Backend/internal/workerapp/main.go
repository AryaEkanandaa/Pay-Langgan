package workerapp

import (
	"context"
	"flag"
	"io"
	"log/slog"
	"os"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/worker"
)

// RecoverCommand is the operator subcommand for manual payment recovery:
// worker recover-payment -retry-event=ID | -recover-checkout=ID [-session-id=..] |
// -recover-autopay=ID -request-id=..
const RecoverCommand = "recover-payment"

// LoadDefaults reads the job settings from the environment. Call config.Load
// first so Backend/.env is loaded.
func LoadDefaults() (Defaults, error) {
	renewal, err := config.LoadBillingWorker()
	if err != nil {
		return Defaults{}, err
	}
	maxConns, err := config.LoadWorkerMaxOpenConns()
	if err != nil {
		return Defaults{}, err
	}
	return Defaults{MaxOpenConns: maxConns, Settings: map[string]Settings{
		JobRenewal:  {Interval: renewal.Interval, Timeout: renewal.Timeout, Limit: renewal.Limit},
		JobEmail:    {},
		JobPayments: {Interval: time.Minute, Timeout: 2 * time.Minute, Limit: 50},
		JobPlatform: {Interval: time.Minute, Timeout: 2 * time.Minute, Limit: 50},
	}}, nil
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
	defaults, err := LoadDefaults()
	if err != nil {
		return err
	}
	opts, recovery, err := Parse(args, preset, defaults, output)
	if err != nil {
		return err
	}
	if recovery.active() {
		return runRecovery(recovery)
	}
	ctx, stop := worker.SignalContext(context.Background())
	defer stop()
	db, err := openPool(cfg, opts.MaxOpenConns)
	if err != nil {
		return err
	}
	defer db.Close()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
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
