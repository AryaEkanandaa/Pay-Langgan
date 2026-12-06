package billing

import (
	"encoding/json"
	"net"
	"net/url"
	"path"
	"strings"

	"pay-langgan/internal/config"
)

func stableHTTPSURL(value string) bool {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || host == "trycloudflare.com" || strings.HasSuffix(host, ".trycloudflare.com") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return false
	}
	return true
}

func imageExtension(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".png", ".jpg", ".jpeg":
		return true
	}
	return false
}

// ValidEmailLogoURL accepts only permanent public HTTPS PNG/JPG addresses
// that email clients can load without signing in.
func ValidEmailLogoURL(value string) bool {
	if !stableHTTPSURL(value) {
		return false
	}
	u, _ := url.Parse(value)
	return imageExtension(u.Path)
}

// localPreviewAsset allows the development asset store (served by the local
// API) in preview mode only, so logos also appear in local email previews.
func localPreviewAsset(value string, cfg *config.Config) bool {
	if cfg == nil || cfg.EmailDeliveryMode != "preview" || cfg.PublicAssetURL == "" {
		return false
	}
	base := strings.TrimRight(cfg.PublicAssetURL, "/") + "/"
	u, err := url.Parse(value)
	if err != nil || !strings.HasPrefix(value, base) || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	host := u.Hostname()
	return (u.Scheme == "http" || u.Scheme == "https") && (host == "localhost" || host == "127.0.0.1") && imageExtension(u.Path)
}

func emailLogoAllowed(value string, cfg *config.Config) bool {
	return ValidEmailLogoURL(value) || localPreviewAsset(value, cfg)
}

// Logo warnings shown next to previews.
const (
	logoWarningLegacy = "Logo lama masih tersimpan langsung di pengaturan dan belum dipindahkan ke penyimpanan aset. Unggah ulang logo agar tampil di email."
	logoWarningURL    = "Logo email harus memakai URL HTTPS permanen berformat PNG/JPG yang dapat dibuka tanpa login."
)

// PrepareInvoiceEmailAppearance checks the logo of an appearance snapshot.
// It never writes files: logos are uploaded once to the asset store when the
// business saves them, so previews and every worker use the same URL. A logo
// that email clients cannot load is dropped (the email shows the business
// name) and a warning explains why.
func PrepareInvoiceEmailAppearance(raw json.RawMessage, cfg *config.Config) (json.RawMessage, string, error) {
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, "", err
	}
	if settings == nil {
		settings = make(map[string]json.RawMessage)
	}
	var logo string
	_ = json.Unmarshal(settings["logo_url"], &logo)
	if logo == "" || emailLogoAllowed(logo, cfg) {
		return raw, "", nil
	}
	warning := logoWarningURL
	if strings.HasPrefix(logo, "data:") {
		warning = logoWarningLegacy
	}
	settings["logo_url"] = json.RawMessage(`""`)
	result, err := json.Marshal(settings)
	return result, warning, err
}
