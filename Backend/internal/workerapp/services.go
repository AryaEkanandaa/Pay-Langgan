package workerapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	billingrepo "pay-langgan/internal/repositories/billing"
	identityrepo "pay-langgan/internal/repositories/identity"
	paymentrepo "pay-langgan/internal/repositories/payment"
	"pay-langgan/internal/services/billing"
	"pay-langgan/internal/services/emailqueue"
	"pay-langgan/internal/services/identity"
	"pay-langgan/internal/services/payment"
	"pay-langgan/internal/services/platformbilling"
	"pay-langgan/internal/services/portal"
	"pay-langgan/internal/worker"
	provider "pay-langgan/pkg/payment"
)

// services is the production Factory: every job shares one worker pool.
type services struct {
	cfg      *config.Config
	db       *database.DB
	logger   *slog.Logger
	xendit   *provider.XenditProvider
	checkout *payment.CheckoutService
}

func (s *services) Job(name string, settings Settings, opts Options) (worker.Job, error) {
	switch name {
	case JobRenewal:
		scheduler, err := billing.NewScheduler(billing.NewRenewalService(s.db), s.logger, settings.Interval, settings.Timeout, settings.Limit)
		if err != nil {
			return worker.Job{}, err
		}
		if !opts.At.IsZero() {
			scheduler.SetCutoff(opts.At)
		}
		job := scheduler.Job()
		if opts.Once {
			job = failOnCount(job, "failure_count")
		}
		return job, nil
	case JobEmail:
		if err := billing.ValidateInvoiceEmailConfig(s.cfg); err != nil {
			return worker.Job{}, err
		}
		if s.cfg.EmailDeliveryMode == "preview" {
			s.logger.Warn("email_preview_mode", "dir", s.cfg.EmailPreviewDir, "note", "preview files contain live links and tokens; development use only")
		}
		queues := emailqueue.Queues{
			Config:   s.cfg,
			Invoices: billing.NewInvoiceService(s.db, billingrepo.NewInvoiceRepository(s.db)),
			Auth:     identity.NewAuthService(identityrepo.NewAuthRepository(s.db), s.cfg),
			Portal:   portal.NewService(s.db, s.cfg),
			Locker:   s.db,
			Interval: settings.Interval,
			Timeout:  settings.Timeout,
		}
		return queues.Job(), nil
	case JobPayments:
		checkout, err := s.checkoutService()
		if err != nil {
			return worker.Job{}, err
		}
		runner, err := payment.NewWorker(checkout, s.logger, settings.Interval, settings.Timeout, settings.Limit)
		if err != nil {
			return worker.Job{}, err
		}
		job := runner.Job()
		if opts.Once {
			job = failOnCount(job, "failures")
		}
		return job, nil
	case JobPlatform:
		xendit, err := s.xenditProvider()
		if err != nil {
			return worker.Job{}, err
		}
		svc, err := platformbilling.NewService(s.db, xendit, s.cfg.AppPublicURL, s.cfg.XenditReturnBaseURL)
		if err != nil {
			return worker.Job{}, err
		}
		job, err := PlatformJob(svc, settings)
		if err != nil {
			return worker.Job{}, err
		}
		if opts.Once {
			job = failOnCount(job, "failures")
		}
		return job, nil
	}
	return worker.Job{}, fmt.Errorf("unknown job %q", name)
}

func (s *services) xenditProvider() (*provider.XenditProvider, error) {
	if s.xendit == nil {
		xendit, err := provider.NewXenditProvider(s.cfg.XenditSecretKey, s.cfg.XenditCallbackToken, s.cfg.XenditBaseURL, s.cfg.XenditMock)
		if err != nil {
			return nil, err
		}
		s.xendit = xendit
	}
	return s.xendit, nil
}

func (s *services) checkoutService() (*payment.CheckoutService, error) {
	if s.checkout != nil {
		return s.checkout, nil
	}
	xendit, err := s.xenditProvider()
	if err != nil {
		return nil, err
	}
	checkout, err := payment.NewCheckoutService(s.db, paymentrepo.NewCheckoutRepository(s.db), xendit, s.cfg.AppPublicURL, s.cfg.XenditReturnBaseURL, s.cfg.CheckoutTTL)
	if err != nil {
		return nil, err
	}
	checkout.SetBusinessGatewayResolver(payment.NewBusinessGatewayService(s.db, s.cfg.SecretVaultOrNil(), s.cfg.APIPublicURL))
	checkout.SetMidtransTrialAuthAmount(s.cfg.MidtransTrialAuthAmountOrDefault())
	checkout.EnableAutopay(s.cfg.AutopayEnabled)
	s.checkout = checkout
	return checkout, nil
}

// PlatformRunner is the platform billing batch: subscription renewals,
// autopay, and the sweepers for stuck charges and checkout sessions.
type PlatformRunner interface {
	RunOnce(ctx context.Context, limit int) (platformbilling.BatchResult, error)
}

// PlatformJob runs one platform billing batch per interval. A batch that
// found nothing to do is logged at debug level.
func PlatformJob(runner PlatformRunner, settings Settings) (worker.Job, error) {
	if runner == nil || settings.Interval <= 0 || settings.Timeout <= 0 || settings.Limit < 1 || settings.Limit > 1000 {
		return worker.Job{}, fmt.Errorf("platform job requires a runner, positive interval/timeout and limit 1..1000")
	}
	return worker.Job{Name: JobPlatform, Interval: settings.Interval, Timeout: settings.Timeout, Run: func(ctx context.Context) ([]any, error) {
		result, err := runner.RunOnce(ctx, settings.Limit)
		attrs := []any{"invoices_created", result.InvoicesCreated, "sessions_checked", result.SessionsChecked,
			"autopay_started", result.AutopayStarted, "autopay_checked", result.AutopayChecked,
			"review_required", result.ReviewRequired, "stuck_charges", result.StuckCharges,
			"stuck_sessions", result.StuckSessions, "failures", result.Failures}
		if err != nil {
			return attrs, err
		}
		if result == (platformbilling.BatchResult{}) {
			return attrs, worker.ErrIdle
		}
		return attrs, nil
	}}, nil
}

// errRecoveryFailed hides provider errors, which may carry response bodies,
// tokens or keys.
var errRecoveryFailed = errors.New("payment recovery failed; inspect checkout_sessions.last_error and webhook_events.last_error")
