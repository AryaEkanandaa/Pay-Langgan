package workerapp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"time"

	"pay-langgan/internal/utils"
)

// Recovery holds the operator-only payment recovery arguments (formerly the
// manual modes of cmd/payments). None of them is a public HTTP endpoint.
type Recovery struct {
	RetryEvent      string
	RecoverCheckout string
	SessionID       string
	RecoverAutopay  string
	RequestID       string
	Timeout         time.Duration
}

func registerRecovery(fs *flag.FlagSet) *Recovery {
	r := &Recovery{Timeout: 2 * time.Minute}
	fs.StringVar(&r.RetryEvent, "retry-event", "", "retry an unprocessed/dead-letter webhook by ID")
	fs.StringVar(&r.RecoverCheckout, "recover-checkout", "", "reconcile one checkout by ID")
	fs.StringVar(&r.SessionID, "session-id", "", "verified provider session ID for a lost creation response")
	fs.StringVar(&r.RecoverAutopay, "recover-autopay", "", "reconcile an automatic charge by local charge ID")
	fs.StringVar(&r.RequestID, "request-id", "", "Xendit payment request ID for automatic charge recovery")
	return r
}

func (r *Recovery) active() bool {
	return r != nil && (r.RetryEvent != "" || r.RecoverCheckout != "" || r.RecoverAutopay != "")
}

// errInvalidRecovery keeps the wording of the former cmd/payments checks.
var errInvalidRecovery = errors.New("invalid payment recovery arguments")

func (r *Recovery) validate() error {
	if r.Timeout <= 0 {
		return errInvalidRecovery
	}
	if r.RecoverAutopay != "" && (!utils.IsID(r.RecoverAutopay) || r.RequestID == "" || r.RetryEvent != "" || r.RecoverCheckout != "") {
		return errInvalidRecovery
	}
	if r.RequestID != "" && r.RecoverAutopay == "" {
		return errInvalidRecovery
	}
	if (r.RetryEvent != "" && !utils.IsID(r.RetryEvent)) || (r.RecoverCheckout != "" && !utils.IsID(r.RecoverCheckout)) ||
		(r.RetryEvent != "" && r.RecoverCheckout != "") || (r.SessionID != "" && r.RecoverCheckout == "") {
		return errInvalidRecovery
	}
	return nil
}

// ParseRecovery reads the arguments of the "recover-payment" subcommand. One
// of -retry-event, -recover-checkout or -recover-autopay is required.
func ParseRecovery(args []string, fs *flag.FlagSet) (*Recovery, error) {
	r := registerRecovery(fs)
	fs.DurationVar(&r.Timeout, "timeout", r.Timeout, "maximum duration of the operation")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if fs.NArg() > 0 {
		return nil, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if !r.active() {
		return nil, fmt.Errorf("recover-payment needs -retry-event, -recover-checkout or -recover-autopay")
	}
	return r, r.validate()
}

// PaymentRecoverer is the part of the checkout service recovery needs.
type PaymentRecoverer interface {
	RecoverAutopay(ctx context.Context, chargeID, requestID string) error
	RetryWebhook(ctx context.Context, eventID string) error
	RecoverCheckout(ctx context.Context, checkoutID, sessionID string) error
}

// Run performs the one recovery operation that was requested.
func (r *Recovery) Run(ctx context.Context, svc PaymentRecoverer) error {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	switch {
	case r.RecoverAutopay != "":
		return svc.RecoverAutopay(ctx, r.RecoverAutopay, r.RequestID)
	case r.RetryEvent != "":
		return svc.RetryWebhook(ctx, r.RetryEvent)
	case r.RecoverCheckout != "":
		return svc.RecoverCheckout(ctx, r.RecoverCheckout, r.SessionID)
	}
	return errInvalidRecovery
}
