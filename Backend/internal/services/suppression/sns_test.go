package suppression

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

const topic = "arn:aws:sns:ap-southeast-3:123456789012:ses-events"

type snsFixture struct {
	service   *Service
	key       *rsa.PrivateKey
	certURL   string
	confirmed atomic.Int32
	server    *httptest.Server
}

func newFixture(t *testing.T) *snsFixture {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "sns.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	f := &snsFixture{key: key}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cert.pem":
			_ = pem.Encode(w, &pem.Block{Type: "CERTIFICATE", Bytes: der})
		case "/confirm":
			f.confirmed.Add(1)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.server.Close)
	f.certURL = f.server.URL + "/cert.pem"
	f.service = &Service{TopicARN: topic, Client: f.server.Client(), AllowHost: func(host string) bool { return host == "127.0.0.1" }}
	return f
}

func (f *snsFixture) sign(t *testing.T, msg *snsMessage, version string) []byte {
	t.Helper()
	msg.SignatureVersion = version
	msg.SigningCertURL = f.certURL
	canonical, err := signedString(msg)
	if err != nil {
		t.Fatal(err)
	}
	var digest []byte
	hash := crypto.SHA256
	if version == "1" {
		sum := sha1.Sum([]byte(canonical))
		digest, hash = sum[:], crypto.SHA1
	} else {
		sum := sha256.Sum256([]byte(canonical))
		digest = sum[:]
	}
	signature, err := rsa.SignPKCS1v15(rand.Reader, f.key, hash, digest)
	if err != nil {
		t.Fatal(err)
	}
	msg.Signature = base64.StdEncoding.EncodeToString(signature)
	body, _ := json.Marshal(msg)
	return body
}

func notification(message string) *snsMessage {
	return &snsMessage{Type: "Notification", MessageId: "m-1", TopicArn: topic, Message: message, Timestamp: "2026-12-05T01:00:00.000Z"}
}

func TestHandleSNSVerifiesSignature(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	delivery := `{"notificationType":"Delivery"}`
	for _, version := range []string{"1", "2"} {
		if _, err := f.service.HandleSNS(ctx, f.sign(t, notification(delivery), version)); err != nil {
			t.Fatalf("valid v%s message rejected: %v", version, err)
		}
	}
	// Tampered message.
	msg := notification(delivery)
	body := f.sign(t, msg, "2")
	var tampered snsMessage
	_ = json.Unmarshal(body, &tampered)
	tampered.Message = `{"notificationType":"Complaint"}`
	body, _ = json.Marshal(tampered)
	if _, err := f.service.HandleSNS(ctx, body); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tampered message accepted: %v", err)
	}
	// Another topic.
	other := notification(delivery)
	other.TopicArn = "arn:aws:sns:ap-southeast-3:123456789012:other"
	if _, err := f.service.HandleSNS(ctx, f.sign(t, other, "2")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("foreign topic accepted: %v", err)
	}
	// Certificate from a host that is not SNS.
	f.service.AllowHost = nil
	if _, err := f.service.HandleSNS(ctx, f.sign(t, notification(delivery), "2")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("non-SNS certificate host accepted: %v", err)
	}
	// Not configured.
	if _, err := (&Service{}).HandleSNS(ctx, []byte(`{}`)); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("unconfigured service: %v", err)
	}
}

func TestHandleSNSConfirmsSubscription(t *testing.T) {
	f := newFixture(t)
	msg := &snsMessage{Type: "SubscriptionConfirmation", MessageId: "m-2", Token: "tok", TopicArn: topic,
		Message: "confirm", SubscribeURL: f.server.URL + "/confirm", Timestamp: "2026-12-05T01:00:00.000Z"}
	if _, err := f.service.HandleSNS(context.Background(), f.sign(t, msg, "2")); err != nil {
		t.Fatal(err)
	}
	if f.confirmed.Load() != 1 {
		t.Fatal("subscription not confirmed")
	}
}

func TestAddresses(t *testing.T) {
	got, reason, err := Addresses(`{"notificationType":"Bounce","bounce":{"bounceType":"Permanent","bouncedRecipients":[{"emailAddress":"Arya <ARYA@Example.com>"},{"emailAddress":"not an address"}]}}`)
	if err != nil || reason != "bounce" || len(got) != 1 || got[0] != "arya@example.com" {
		t.Fatalf("permanent bounce: %v %q %v", got, reason, err)
	}
	if got, _, _ := Addresses(`{"notificationType":"Bounce","bounce":{"bounceType":"Transient","bouncedRecipients":[{"emailAddress":"a@example.com"}]}}`); len(got) != 0 {
		t.Fatal("transient bounce suppressed")
	}
	got, reason, _ = Addresses(`{"eventType":"Complaint","complaint":{"complainedRecipients":[{"emailAddress":"b@example.com"}]}}`)
	if reason != "complaint" || len(got) != 1 {
		t.Fatalf("complaint: %v %q", got, reason)
	}
	if _, _, err = Addresses(`not json`); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid event accepted")
	}
}
