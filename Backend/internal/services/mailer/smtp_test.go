package mailer

import (
	"errors"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
)

func TestBuildMessageMultipartAndHeaders(t *testing.T) {
	from := &mail.Address{Name: "Toko\r\nBcc: x@evil.test via PayLanggan", Address: "billing@example.com"}
	from.Name = headerValue(from.Name)
	raw, err := buildMessage(from, &mail.Address{Address: "pelanggan@example.com"}, Message{
		Subject: "Invoice\r\nBcc: attacker@evil.test", HTML: "<p>Halo</p>", Text: "Halo",
		MessageID: "invoice-1", ReplyTo: "owner@toko.test", ListUnsubscribe: "https://api.example.com/u/abc",
	})
	if err != nil {
		t.Fatal(err)
	}
	msg := string(raw)
	head := msg[:strings.Index(msg, "\r\n\r\n")]
	for _, want := range []string{"multipart/alternative", "Reply-To: <owner@toko.test>", "List-Unsubscribe: <https://api.example.com/u/abc>", "List-Unsubscribe-Post: List-Unsubscribe=One-Click", "Message-ID: <invoice-1@example.com>"} {
		if !strings.Contains(head, want) {
			t.Fatalf("header %q missing in\n%s", want, head)
		}
	}
	for _, line := range strings.Split(head, "\r\n") {
		if strings.HasPrefix(strings.ToLower(line), "bcc:") {
			t.Fatalf("header injection: %q", line)
		}
	}
	if !strings.Contains(msg, "text/plain; charset=UTF-8") || !strings.Contains(msg, "text/html; charset=UTF-8") {
		t.Fatal("both parts expected")
	}
}

func TestBuildMessageHTMLOnlyAndUnsafeUnsubscribe(t *testing.T) {
	raw, err := buildMessage(&mail.Address{Address: "a@example.com"}, &mail.Address{Address: "b@example.com"}, Message{HTML: "<p>x</p>", ListUnsubscribe: "javascript:alert(1)"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "multipart") || strings.Contains(string(raw), "List-Unsubscribe") {
		t.Fatal("unexpected multipart or unsafe unsubscribe header")
	}
	if _, err := buildMessage(&mail.Address{Address: "a@example.com"}, &mail.Address{Address: "b@example.com"}, Message{}); err == nil {
		t.Fatal("empty body accepted")
	}
}

func TestClassifySMTPErrors(t *testing.T) {
	cases := []struct {
		stage     string
		err       error
		code      string
		permanent bool
	}{
		{"rcpt", &textproto.Error{Code: 550, Msg: "no such user"}, "smtp_rejected", true},
		{"rcpt", &textproto.Error{Code: 451, Msg: "try later"}, "smtp_unavailable", false},
		{"auth", &textproto.Error{Code: 535, Msg: "bad credentials"}, "smtp_auth", false},
		{"dial", errors.New("connection refused"), "smtp_unavailable", false},
	}
	for _, c := range cases {
		var e *Error
		if !errors.As(classify(c.stage, c.err), &e) || e.Code != c.code || e.Permanent() != c.permanent {
			t.Fatalf("%s %v => %+v", c.stage, c.err, e)
		}
		if strings.Contains(e.Error(), "credentials") || strings.Contains(e.Error(), "no such user") {
			t.Fatal("server response leaked into code")
		}
	}
}
