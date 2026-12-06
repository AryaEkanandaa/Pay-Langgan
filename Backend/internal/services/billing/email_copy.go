package billing

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Email kinds whose subject and message a business can change. They are
// stored in meta.invoice.emails as {kind: {subject, message}}; an empty value
// keeps the built-in text. The older meta.invoice.email_subject and
// email_message are read as invoice_issued.
const (
	CopyInvoiceIssued    = "invoice_issued"
	CopyInvoiceDue       = "invoice_due"
	CopyPaymentSucceeded = "payment_succeeded"
	CopyPaymentFailed    = "payment_failed"
	CopyTrialStarted     = "trial_started"
	CopyTrialEnding      = "trial_ending"
)

// EmailCopyKinds lists every customizable kind, in display order.
var EmailCopyKinds = []string{CopyInvoiceIssued, CopyInvoiceDue, CopyPaymentSucceeded, CopyPaymentFailed, CopyTrialStarted, CopyTrialEnding}

const (
	maxEmailSubject = 150
	maxEmailMessage = 1000
)

var invoicePlaceholders = []string{"business_name", "customer_name", "invoice_number", "total", "due_date"}

// EmailPlaceholders are the placeholders each kind accepts. Keep in sync with
// Frontend/src/lib/emailCopy.ts.
var EmailPlaceholders = map[string][]string{
	CopyInvoiceIssued:    invoicePlaceholders,
	CopyInvoiceDue:       invoicePlaceholders,
	CopyPaymentSucceeded: invoicePlaceholders,
	CopyPaymentFailed:    append(append([]string{}, invoicePlaceholders...), "failure_reason"),
	CopyTrialStarted:     {"business_name", "customer_name", "plan", "trial_end"},
	CopyTrialEnding:      {"business_name", "customer_name", "plan", "trial_end"},
}

// EmailCopy is the custom text of one email kind.
type EmailCopy struct {
	Subject string `json:"subject"`
	Message string `json:"message"`
}

var placeholderPattern = regexp.MustCompile(`\{\{([^{}]*)\}\}`)

// EmailCopyError explains why custom email text was rejected. Message is
// shown to the business as is.
type EmailCopyError struct{ Message string }

func (e *EmailCopyError) Error() string { return e.Message }

var emailCopyLabels = map[string]string{
	CopyInvoiceIssued:    "Invoice terbit",
	CopyInvoiceDue:       "Pengingat jatuh tempo",
	CopyPaymentSucceeded: "Pembayaran berhasil",
	CopyPaymentFailed:    "Pembayaran gagal",
	CopyTrialStarted:     "Trial dimulai",
	CopyTrialEnding:      "Trial segera berakhir",
}

func copyError(kind, format string, args ...any) error {
	return &EmailCopyError{Message: emailCopyLabels[kind] + ": " + fmt.Sprintf(format, args...)}
}

func checkCopyText(kind, field, value string, limit int) error {
	if utf8.RuneCountInString(value) > limit {
		return copyError(kind, "%s maksimal %d karakter.", field, limit)
	}
	if field == "subjek" && strings.ContainsAny(value, "\r\n") {
		return copyError(kind, "subjek harus satu baris.")
	}
	allowed := map[string]bool{}
	for _, name := range EmailPlaceholders[kind] {
		allowed[name] = true
	}
	for _, match := range placeholderPattern.FindAllStringSubmatch(value, -1) {
		if !allowed[match[1]] {
			return copyError(kind, "placeholder {{%s}} tidak tersedia untuk jenis email ini.", match[1])
		}
	}
	return nil
}

func checkCopy(kind string, c EmailCopy) error {
	if err := checkCopyText(kind, "subjek", c.Subject, maxEmailSubject); err != nil {
		return err
	}
	return checkCopyText(kind, "pesan", c.Message, maxEmailMessage)
}

// ValidateEmailCopy checks the custom email text in invoice settings
// (meta.invoice) before they are saved.
func ValidateEmailCopy(settings map[string]any) error {
	if settings == nil {
		return nil
	}
	legacy := EmailCopy{}
	for key, target := range map[string]*string{"email_subject": &legacy.Subject, "email_message": &legacy.Message} {
		switch value := settings[key].(type) {
		case nil:
		case string:
			*target = value
		default:
			return &EmailCopyError{Message: "Subjek dan pesan email harus berupa teks."}
		}
	}
	if err := checkCopy(CopyInvoiceIssued, legacy); err != nil {
		return err
	}
	raw, ok := settings["emails"]
	if !ok || raw == nil {
		return nil
	}
	emails, ok := raw.(map[string]any)
	if !ok {
		return &EmailCopyError{Message: "Pengaturan teks email tidak valid."}
	}
	for kind, value := range emails {
		if _, known := EmailPlaceholders[kind]; !known {
			return &EmailCopyError{Message: fmt.Sprintf("Jenis email %q tidak dikenal.", kind)}
		}
		fields, ok := value.(map[string]any)
		if !ok {
			return copyError(kind, "pengaturan tidak valid.")
		}
		var c EmailCopy
		for key, field := range fields {
			text, ok := field.(string)
			if !ok {
				return copyError(kind, "subjek dan pesan harus berupa teks.")
			}
			switch key {
			case "subject":
				c.Subject = text
			case "message":
				c.Message = text
			default:
				return copyError(kind, "kolom %q tidak dikenal.", key)
			}
		}
		if err := checkCopy(kind, c); err != nil {
			return err
		}
	}
	return nil
}

// copyFor returns the custom text of a kind, if any.
func (a EmailAppearance) copyFor(kind string) EmailCopy {
	c := a.Emails[kind]
	if kind == CopyInvoiceIssued {
		if c.Subject == "" {
			c.Subject = a.Subject
		}
		if c.Message == "" {
			c.Message = a.Message
		}
	}
	return c
}

// fillPlaceholders replaces known placeholders; anything else stays as
// typed (saved text is validated, so this only matters for old data).
func fillPlaceholders(text string, values map[string]string) string {
	return placeholderPattern.ReplaceAllStringFunc(text, func(match string) string {
		if value, ok := values[match[2:len(match)-2]]; ok {
			return value
		}
		return match
	})
}

// applyCopy sets subjectOverride and messageOverride on renderer props.
func applyCopy(props map[string]any, c EmailCopy, values map[string]string) {
	if c.Subject != "" {
		props["subjectOverride"] = oneLine(fillPlaceholders(c.Subject, values))
	}
	if c.Message != "" {
		props["messageOverride"] = fillPlaceholders(c.Message, values)
	}
}

var emailZone = func() *time.Location {
	if zone, err := time.LoadLocation("Asia/Makassar"); err == nil {
		return zone
	}
	return time.FixedZone("WITA", 8*60*60)
}()

// copyDate formats a moment the way the templates show dates.
func copyDate(t time.Time) string { return t.In(emailZone).Format("02/01/2006") }
