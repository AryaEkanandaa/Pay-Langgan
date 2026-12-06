package main

import (
	"context"
	"log"
	"log/slog"
	"os"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	repo "pay-langgan/internal/repositories/billing"
	identityrepo "pay-langgan/internal/repositories/identity"
	"pay-langgan/internal/services/billing"
	"pay-langgan/internal/services/emailqueue"
	"pay-langgan/internal/services/identity"
	"pay-langgan/internal/services/portal"
	"pay-langgan/internal/worker"
)

// email-worker drains every outgoing email queue. It stops cleanly on
// SIGINT/SIGTERM: a message already handed to the SMTP server is recorded as
// sent, and a claimed message that was not sent yet goes back to the queue.
func main() {
	cfg := config.Load()
	if err := billing.ValidateInvoiceEmailConfig(cfg); err != nil {
		log.Fatal(err)
	}
	db, err := database.NewWorker(cfg.DBHost, cfg.DBPort, cfg.RLSWorkerDBUser, cfg.RLSWorkerDBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if cfg.EmailDeliveryMode == "preview" {
		logger.Warn("email_preview_mode", "dir", cfg.EmailPreviewDir, "note", "preview files contain live links and tokens; development use only")
	}
	queues := emailqueue.Queues{
		Config:   cfg,
		Invoices: billing.NewInvoiceService(db, repo.NewInvoiceRepository(db)),
		Auth:     identity.NewAuthService(identityrepo.NewAuthRepository(db), cfg),
		Portal:   portal.NewService(db, cfg),
		Locker:   db,
	}
	ctx, stop := worker.SignalContext(context.Background())
	defer stop()
	if err := worker.Run(ctx, logger, queues.Job()); err != nil {
		log.Fatal(err)
	}
}
