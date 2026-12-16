// Package suppression records addresses that must not receive email:
// permanent bounces and complaints reported by Amazon SES (through SNS) or
// Brevo, and manual blocks. Every email worker checks the list before sending.
package suppression

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jmoiron/sqlx"
)

// Errors returned by HandleSNS and HandleBrevo.
var (
	ErrNotConfigured = errors.New("mail provider notifications are not configured")
	ErrInvalid       = errors.New("invalid mail provider notification")
)

// snsHost accepts only Amazon SNS endpoints for certificates and
// subscription confirmations.
var snsHost = regexp.MustCompile(`^sns\.[a-z0-9-]+\.amazonaws\.com(\.cn)?$`)

// Service handles mail provider notifications. TopicARN is the only SNS topic
// accepted (SES_SNS_TOPIC_ARN). BrevoToken is the bearer token Brevo must send
// (BREVO_WEBHOOK_TOKEN). An empty value turns that provider off.
type Service struct {
	DB         sqlx.ExtContext
	TopicARN   string
	BrevoToken string
	Client     *http.Client
	// AllowHost overrides the SNS host check (tests only).
	AllowHost func(host string) bool

	mu    sync.Mutex
	certs map[string]*x509.Certificate
}

// NewService returns a service with a short-timeout HTTP client.
func NewService(db sqlx.ExtContext, topicARN, brevoToken string) *Service {
	return &Service{DB: db, TopicARN: topicARN, BrevoToken: strings.TrimSpace(brevoToken), Client: &http.Client{Timeout: 5 * time.Second}}
}

type snsMessage struct {
	Type             string
	MessageId        string
	Token            string
	TopicArn         string
	Subject          *string
	Message          string
	SubscribeURL     string
	Timestamp        string
	SignatureVersion string
	Signature        string
	SigningCertURL   string
}

// HandleSNS verifies one SNS HTTP delivery and applies it: subscription
// confirmations are confirmed, SES bounce and complaint notifications are
// recorded. It returns the number of addresses suppressed.
func (s *Service) HandleSNS(ctx context.Context, body []byte) (int, error) {
	if s.TopicARN == "" {
		return 0, ErrNotConfigured
	}
	var msg snsMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if msg.TopicArn != s.TopicARN {
		return 0, fmt.Errorf("%w: unexpected topic", ErrInvalid)
	}
	if err := s.verify(ctx, &msg); err != nil {
		return 0, err
	}
	switch msg.Type {
	case "SubscriptionConfirmation":
		return 0, s.confirm(ctx, msg.SubscribeURL)
	case "UnsubscribeConfirmation":
		return 0, nil
	case "Notification":
		return s.record(ctx, msg.Message)
	}
	return 0, fmt.Errorf("%w: unknown type", ErrInvalid)
}

// signedString builds the canonical string SNS signs.
func signedString(msg *snsMessage) (string, error) {
	var b strings.Builder
	add := func(key, value string) { b.WriteString(key + "\n" + value + "\n") }
	switch msg.Type {
	case "Notification":
		add("Message", msg.Message)
		add("MessageId", msg.MessageId)
		if msg.Subject != nil {
			add("Subject", *msg.Subject)
		}
		add("Timestamp", msg.Timestamp)
		add("TopicArn", msg.TopicArn)
		add("Type", msg.Type)
	case "SubscriptionConfirmation", "UnsubscribeConfirmation":
		add("Message", msg.Message)
		add("MessageId", msg.MessageId)
		add("SubscribeURL", msg.SubscribeURL)
		add("Timestamp", msg.Timestamp)
		add("Token", msg.Token)
		add("TopicArn", msg.TopicArn)
		add("Type", msg.Type)
	default:
		return "", fmt.Errorf("%w: unknown type", ErrInvalid)
	}
	return b.String(), nil
}

func (s *Service) snsURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return nil, fmt.Errorf("%w: SNS URL", ErrInvalid)
	}
	allowed := snsHost.MatchString(u.Hostname())
	if s.AllowHost != nil {
		allowed = s.AllowHost(u.Hostname())
	}
	if !allowed {
		return nil, fmt.Errorf("%w: SNS host", ErrInvalid)
	}
	return u, nil
}

func (s *Service) verify(ctx context.Context, msg *snsMessage) error {
	canonical, err := signedString(msg)
	if err != nil {
		return err
	}
	signature, err := base64.StdEncoding.DecodeString(msg.Signature)
	if err != nil || len(signature) == 0 {
		return fmt.Errorf("%w: signature encoding", ErrInvalid)
	}
	cert, err := s.certificate(ctx, msg.SigningCertURL)
	if err != nil {
		return err
	}
	key, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return fmt.Errorf("%w: certificate key", ErrInvalid)
	}
	var digest []byte
	var hash crypto.Hash
	switch msg.SignatureVersion {
	case "1":
		sum := sha1.Sum([]byte(canonical))
		digest, hash = sum[:], crypto.SHA1
	case "2":
		sum := sha256.Sum256([]byte(canonical))
		digest, hash = sum[:], crypto.SHA256
	default:
		return fmt.Errorf("%w: signature version", ErrInvalid)
	}
	if err = rsa.VerifyPKCS1v15(key, hash, digest, signature); err != nil {
		return fmt.Errorf("%w: signature", ErrInvalid)
	}
	return nil
}

func (s *Service) certificate(ctx context.Context, raw string) (*x509.Certificate, error) {
	u, err := s.snsURL(raw)
	if err != nil || !strings.HasSuffix(u.Path, ".pem") {
		return nil, fmt.Errorf("%w: certificate URL", ErrInvalid)
	}
	key := u.String()
	s.mu.Lock()
	cert := s.certs[key]
	s.mu.Unlock()
	if cert != nil && time.Now().Before(cert.NotAfter) {
		return cert, nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, key, nil)
	if err != nil {
		return nil, err
	}
	response, err := s.Client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch SNS certificate: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch SNS certificate: HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("%w: certificate PEM", ErrInvalid)
	}
	cert, err = x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: certificate", ErrInvalid)
	}
	if now := time.Now(); now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
		return nil, fmt.Errorf("%w: certificate validity", ErrInvalid)
	}
	s.mu.Lock()
	if s.certs == nil {
		s.certs = make(map[string]*x509.Certificate)
	}
	s.certs[key] = cert
	s.mu.Unlock()
	return cert, nil
}

func (s *Service) confirm(ctx context.Context, raw string) error {
	u, err := s.snsURL(raw)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	response, err := s.Client.Do(request)
	if err != nil {
		return fmt.Errorf("confirm SNS subscription: %w", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("confirm SNS subscription: HTTP %d", response.StatusCode)
	}
	return nil
}

// sesEvent is the part of an SES notification (or event publishing record)
// used here.
type sesEvent struct {
	NotificationType string `json:"notificationType"`
	EventType        string `json:"eventType"`
	Bounce           struct {
		BounceType        string `json:"bounceType"`
		BouncedRecipients []struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"bouncedRecipients"`
	} `json:"bounce"`
	Complaint struct {
		ComplainedRecipients []struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"complainedRecipients"`
	} `json:"complaint"`
}

// Addresses returns the addresses to suppress and the reason. Transient
// bounces (mailbox full, throttling) are not suppressed: the queue retries.
func Addresses(message string) ([]string, string, error) {
	var event sesEvent
	if err := json.Unmarshal([]byte(message), &event); err != nil {
		return nil, "", fmt.Errorf("%w: SES event", ErrInvalid)
	}
	kind := event.NotificationType
	if kind == "" {
		kind = event.EventType
	}
	var raw []string
	reason := ""
	switch kind {
	case "Bounce":
		if event.Bounce.BounceType != "Permanent" {
			return nil, "", nil
		}
		reason = "bounce"
		for _, r := range event.Bounce.BouncedRecipients {
			raw = append(raw, r.EmailAddress)
		}
	case "Complaint":
		reason = "complaint"
		for _, r := range event.Complaint.ComplainedRecipients {
			raw = append(raw, r.EmailAddress)
		}
	default:
		return nil, "", nil
	}
	var result []string
	for _, value := range raw {
		if email, ok := normalizeAddress(value); ok {
			result = append(result, email)
		}
	}
	return result, reason, nil
}

// normalizeAddress returns the address the way email_suppressions stores it.
func normalizeAddress(value string) (string, bool) {
	address, err := mail.ParseAddress(value)
	if err != nil {
		return "", false
	}
	email := strings.ToLower(strings.TrimSpace(address.Address))
	return email, email != "" && len(email) <= 320
}

func (s *Service) record(ctx context.Context, message string) (int, error) {
	addresses, reason, err := Addresses(message)
	if err != nil || len(addresses) == 0 {
		return 0, err
	}
	return s.suppress(ctx, addresses, reason, "ses")
}

func (s *Service) suppress(ctx context.Context, addresses []string, reason, source string) (int, error) {
	for _, email := range addresses {
		// A complaint is stronger than a bounce and is never downgraded.
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO email_suppressions(email,reason,source) VALUES($1,$2,$3)
 ON CONFLICT(email) DO UPDATE SET reason=CASE WHEN email_suppressions.reason='complaint' THEN 'complaint' ELSE EXCLUDED.reason END`, email, reason, source); err != nil {
			return 0, err
		}
	}
	return len(addresses), nil
}
