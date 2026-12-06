// Package emailrender calls the React Email renderer
// (Frontend/scripts/email-render-server.ts). Every outgoing email, from
// invoices to password resets, is rendered there; there is no second
// template system to keep in sync.
package emailrender

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/services/delivery"
)

// Rendered is one rendered message.
type Rendered struct {
	Subject string
	HTML    string
	Text    string
}

const requestTimeout = 8 * time.Second

// ValidateURL accepts only a private loopback address (or empty).
func ValidateURL(value string) error {
	if value == "" {
		return nil
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return fmt.Errorf("EMAIL_RENDERER_URL must be an http://127.0.0.1:port address")
	}
	return nil
}

// OneLine removes line breaks (for subjects and header values).
func OneLine(value string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(value))
}

// Call renders one template. Connection problems and server errors are
// transient (renderer_unavailable); a 4xx answer means the data itself is
// invalid and is permanent (render_failed).
func Call(ctx context.Context, cfg *config.Config, kind string, props map[string]any) (Rendered, error) {
	if cfg.EmailRendererURL == "" {
		return Rendered{}, delivery.Transient("renderer_unavailable", errors.New("EMAIL_RENDERER_URL is not configured"))
	}
	if err := ValidateURL(cfg.EmailRendererURL); err != nil {
		return Rendered{}, delivery.Transient("renderer_unavailable", err)
	}
	payload, err := json.Marshal(map[string]any{"type": kind, "props": props})
	if err != nil {
		return Rendered{}, delivery.Permanent("render_failed", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.EmailRendererURL+"/render", bytes.NewReader(payload))
	if err != nil {
		return Rendered{}, delivery.Transient("renderer_unavailable", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Timeout: requestTimeout}).Do(request)
	if err != nil {
		return Rendered{}, delivery.Transient("renderer_unavailable", fmt.Errorf("email renderer unavailable: %w", err))
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 && response.StatusCode < 500 {
		return Rendered{}, delivery.Permanent("render_failed", fmt.Errorf("email renderer rejected %s (HTTP %d)", kind, response.StatusCode))
	}
	if response.StatusCode != http.StatusOK {
		return Rendered{}, delivery.Transient("renderer_unavailable", fmt.Errorf("email renderer returned HTTP %d", response.StatusCode))
	}
	var rendered struct {
		Subject string `json:"subject"`
		HTML    string `json:"html"`
		Text    string `json:"text"`
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&rendered); err != nil {
		return Rendered{}, delivery.Transient("renderer_unavailable", err)
	}
	if rendered.Subject == "" || rendered.HTML == "" {
		return Rendered{}, delivery.Permanent("render_failed", fmt.Errorf("email renderer returned empty content"))
	}
	return Rendered{Subject: OneLine(rendered.Subject), HTML: rendered.HTML, Text: rendered.Text}, nil
}

// AccessLink renders a one-time sign-in email (kind "portal-link" or
// "password-reset").
func AccessLink(ctx context.Context, cfg *config.Config, kind string, brand map[string]string, recipient, link string, minutes int) (Rendered, error) {
	if kind != "portal-link" && kind != "password-reset" {
		return Rendered{}, delivery.Permanent("render_failed", fmt.Errorf("unknown access link kind %q", kind))
	}
	return Call(ctx, cfg, kind, map[string]any{"brand": brand, "recipient": recipient, "link": link, "expiresInMinutes": minutes})
}
