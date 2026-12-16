package suppression

import (
	"context"
	"errors"
	"testing"
)

func TestBrevoAddress(t *testing.T) {
	for event, want := range map[string]string{
		"hard_bounce": "bounce", "invalid_email": "bounce", "spam": "complaint",
		"soft_bounce": "", "deferred": "", "blocked": "", "error": "", "unsubscribed": "", "delivered": "", "request": "",
	} {
		email, reason, err := BrevoAddress([]byte(`{"event":"` + event + `","email":" ARYA@Example.com ","id":1,"ts_event":1598034509}`))
		if err != nil || reason != want || (want != "" && email != "arya@example.com") || (want == "" && email != "") {
			t.Errorf("%s: %q %q %v", event, email, reason, err)
		}
	}
	if email, _, err := BrevoAddress([]byte(`{"event":"hard_bounce","email":""}`)); email != "" || err != nil {
		t.Fatalf("empty address: %q %v", email, err)
	}
	for _, body := range []string{`not json`, `{}`, `[]`} {
		if _, _, err := BrevoAddress([]byte(body)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s accepted: %v", body, err)
		}
	}
}

func TestHandleBrevoRequiresToken(t *testing.T) {
	ctx, body := context.Background(), []byte(`{"event":"delivered","email":"a@example.com"}`)
	s := NewService(nil, "", " secret-token ")
	for _, header := range []string{"", "Bearer", "Bearer ", "Bearer wrong", "secret-token", "Basic secret-token"} {
		if _, err := s.HandleBrevo(ctx, header, body); !errors.Is(err, ErrUnauthorized) {
			t.Errorf("%q accepted: %v", header, err)
		}
	}
	for _, header := range []string{"Bearer secret-token", "bearer secret-token"} {
		if count, err := s.HandleBrevo(ctx, header, body); err != nil || count != 0 {
			t.Errorf("%q rejected: %d %v", header, count, err)
		}
	}
	if _, err := NewService(nil, "", "").HandleBrevo(ctx, "Bearer ", body); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("unconfigured service: %v", err)
	}
}
