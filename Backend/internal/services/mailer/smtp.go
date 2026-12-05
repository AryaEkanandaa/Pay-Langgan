package mailer

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"pay-langgan/internal/config"
)

// sendTimeout bounds one SMTP conversation. Delivery queues lease a job for
// longer than this, so a slow server cannot cause a second concurrent send.
const sendTimeout = 50 * time.Second

// Message is one outgoing email. HTML is required; Text is the plain-text
// alternative (both are sent as multipart/alternative when Text is set).
type Message struct {
	To        string
	ReplyTo   string
	Subject   string
	HTML      string
	Text      string
	MessageID string
	// FromName replaces the display name of MAIL_FROM, for example
	// "Toko Contoh via PayLanggan". The address always stays MAIL_FROM.
	FromName string
	// ListUnsubscribe is an https URL for one-click unsubscribe (RFC 8058).
	ListUnsubscribe string
}

// Error is a classified delivery failure. Code is safe to store and show; it
// never contains server responses or credentials.
type Error struct {
	Code      string
	permanent bool
	err       error
}

func (e *Error) Error() string        { return e.Code }
func (e *Error) Unwrap() error        { return e.err }
func (e *Error) DeliveryCode() string { return e.Code }
func (e *Error) Permanent() bool      { return e.permanent }

func failure(code string, permanent bool, err error) error {
	return &Error{Code: code, permanent: permanent, err: err}
}

// classify turns an SMTP reply into a delivery error: 5xx replies are
// permanent rejections, everything else is retried.
func classify(stage string, err error) error {
	var reply *textproto.Error
	if errors.As(err, &reply) {
		if stage == "auth" {
			return failure("smtp_auth", false, err)
		}
		if reply.Code >= 500 && reply.Code < 600 {
			return failure("smtp_rejected", true, err)
		}
	}
	if stage == "auth" {
		return failure("smtp_auth", false, err)
	}
	return failure("smtp_unavailable", false, err)
}

// headerValue removes line breaks so values cannot inject headers.
func headerValue(value string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(value))
}

// Send delivers one message. An in-flight conversation is not aborted when
// ctx is cancelled (to avoid a duplicate after the server already accepted
// the message); callers check ctx before calling Send.
func Send(ctx context.Context, cfg *config.Config, msg Message) error {
	from, err := mail.ParseAddress(cfg.MailFrom)
	if err != nil || cfg.SMTPHost == "" {
		return failure("smtp_config", false, fmt.Errorf("SMTP sender and host required"))
	}
	target, err := mail.ParseAddress(msg.To)
	if err != nil {
		return failure("invalid_recipient", true, err)
	}
	if msg.FromName != "" {
		from = &mail.Address{Name: headerValue(msg.FromName), Address: from.Address}
	}
	message, err := buildMessage(from, target, msg)
	if err != nil {
		return failure("invalid_message", true, err)
	}
	sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout)
	defer cancel()
	address := net.JoinHostPort(cfg.SMTPHost, cfg.SMTPPort)
	dialer := net.Dialer{Timeout: 20 * time.Second}
	var conn net.Conn
	tlsCfg := &tls.Config{ServerName: cfg.SMTPHost, MinVersion: tls.VersionTLS12}
	if cfg.SMTPImplicitTLS {
		conn, err = (&tls.Dialer{NetDialer: &dialer, Config: tlsCfg}).DialContext(sendCtx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(sendCtx, "tcp", address)
	}
	if err != nil {
		return classify("dial", err)
	}
	defer conn.Close()
	deadline, _ := sendCtx.Deadline()
	_ = conn.SetDeadline(deadline)
	client, err := smtp.NewClient(conn, cfg.SMTPHost)
	if err != nil {
		return classify("hello", err)
	}
	defer client.Close()
	if !cfg.SMTPImplicitTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return failure("smtp_tls_unavailable", false, fmt.Errorf("SMTP requires TLS"))
		}
		if err = client.StartTLS(tlsCfg); err != nil {
			return classify("tls", err)
		}
	}
	if cfg.SMTPUsername != "" {
		if err = client.Auth(smtp.PlainAuth("", cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPHost)); err != nil {
			return classify("auth", err)
		}
	}
	if err = client.Mail(from.Address); err != nil {
		return classify("mail", err)
	}
	if err = client.Rcpt(target.Address); err != nil {
		return classify("rcpt", err)
	}
	writer, err := client.Data()
	if err != nil {
		return classify("data", err)
	}
	if _, err = writer.Write(message); err != nil {
		return classify("data", err)
	}
	if err = writer.Close(); err != nil {
		return classify("data", err)
	}
	// DATA accepted means the server owns the message; a QUIT failure is not a retry.
	_ = client.Quit()
	return nil
}

func buildMessage(from, to *mail.Address, msg Message) ([]byte, error) {
	if msg.HTML == "" {
		return nil, fmt.Errorf("empty message body")
	}
	domain := from.Address[strings.LastIndex(from.Address, "@")+1:]
	var b strings.Builder
	b.WriteString("From: " + from.String() + "\r\n")
	b.WriteString("To: " + to.String() + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", headerValue(msg.Subject)) + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	if id := headerValue(msg.MessageID); id != "" {
		b.WriteString("Message-ID: <" + id + "@" + domain + ">\r\n")
	}
	if reply := headerValue(msg.ReplyTo); reply != "" {
		if parsed, err := mail.ParseAddress(reply); err == nil {
			b.WriteString("Reply-To: " + parsed.String() + "\r\n")
		}
	}
	if link := headerValue(msg.ListUnsubscribe); strings.HasPrefix(link, "https://") {
		b.WriteString("List-Unsubscribe: <" + link + ">\r\n")
		b.WriteString("List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n")
	}
	b.WriteString("MIME-Version: 1.0\r\n")
	if msg.Text == "" {
		b.WriteString("Content-Type: text/html; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		if err := writeQuotedPrintable(&b, msg.HTML); err != nil {
			return nil, err
		}
		return []byte(b.String()), nil
	}
	boundary, err := randomBoundary()
	if err != nil {
		return nil, err
	}
	b.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n")
	for _, part := range []struct{ kind, body string }{{"text/plain", msg.Text}, {"text/html", msg.HTML}} {
		b.WriteString("--" + boundary + "\r\nContent-Type: " + part.kind + "; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		if err := writeQuotedPrintable(&b, part.body); err != nil {
			return nil, err
		}
		b.WriteString("\r\n")
	}
	b.WriteString("--" + boundary + "--\r\n")
	return []byte(b.String()), nil
}

func writeQuotedPrintable(b *strings.Builder, body string) error {
	encoded := quotedprintable.NewWriter(b)
	if _, err := encoded.Write([]byte(body)); err != nil {
		return err
	}
	return encoded.Close()
}

func randomBoundary() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return "pl-" + hex.EncodeToString(raw), nil
}
