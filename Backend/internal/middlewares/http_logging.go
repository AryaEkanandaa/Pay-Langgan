package middlewares

import (
	"encoding/json"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"pay-langgan/internal/utils"
)

// accessLogLine has the fields of Echo's default request log, with the URI
// redacted (utils.RedactURI): paths carry checkout, invoice email,
// unsubscribe and webhook secrets.
type accessLogLine struct {
	Time         string `json:"time"`
	ID           string `json:"id"`
	RemoteIP     string `json:"remote_ip"`
	Host         string `json:"host"`
	Method       string `json:"method"`
	URI          string `json:"uri"`
	UserAgent    string `json:"user_agent"`
	Status       int    `json:"status"`
	Error        string `json:"error"`
	Latency      int64  `json:"latency"`
	LatencyHuman string `json:"latency_human"`
	BytesIn      string `json:"bytes_in"`
	BytesOut     int64  `json:"bytes_out"`
}

// RequestLogger replaces middleware.Logger(): one JSON line per request on
// stdout, without bearer secrets in the URI.
func RequestLogger() echo.MiddlewareFunc {
	return requestLogger(os.Stdout)
}

func requestLogger(out io.Writer) echo.MiddlewareFunc {
	var mu sync.Mutex
	encoder := json.NewEncoder(out)
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogLatency: true, LogRemoteIP: true, LogHost: true, LogMethod: true, LogURIPath: true,
		LogUserAgent: true, LogStatus: true, LogError: true, LogRequestID: true,
		LogContentLength: true, LogResponseSize: true,
		LogValuesFunc: func(c echo.Context, v middleware.RequestLoggerValues) error {
			line := accessLogLine{
				Time: v.StartTime.UTC().Format(time.RFC3339Nano), ID: v.RequestID, RemoteIP: v.RemoteIP,
				Host: v.Host, Method: v.Method, URI: utils.RedactURI(v.URIPath, c.Request().URL.RawQuery),
				UserAgent: v.UserAgent, Status: v.Status, Latency: v.Latency.Nanoseconds(),
				LatencyHuman: v.Latency.String(), BytesIn: v.ContentLength, BytesOut: v.ResponseSize,
			}
			if line.BytesIn == "" {
				line.BytesIn = "0"
			}
			if v.Error != nil {
				line.Error = v.Error.Error()
				// The status Echo will send for the error, as the default
				// logger reports it.
				if he, ok := v.Error.(*echo.HTTPError); ok {
					line.Status = he.Code
				} else if line.Status < 400 {
					line.Status = 500
				}
			}
			mu.Lock()
			defer mu.Unlock()
			return encoder.Encode(line)
		},
	})
}

// SecurityHeaders sets defaults for every API response. Handlers that serve
// HTML (invoice email page, unsubscribe page) set their own stricter
// Content-Security-Policy, which replaces this one. HSTS is only sent in
// production, where the API is served over HTTPS.
func SecurityHeaders(production bool) echo.MiddlewareFunc {
	hsts := "max-age=" + strconv.Itoa(365*24*60*60)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			header := c.Response().Header()
			header.Set("X-Content-Type-Options", "nosniff")
			header.Set("Referrer-Policy", "no-referrer")
			// API responses are data, never a page to frame. Logos under
			// /public-assets keep only frame-ancestors, so opening one
			// directly still shows the image.
			if strings.HasPrefix(c.Request().URL.Path, "/public-assets/") {
				header.Set("Content-Security-Policy", "frame-ancestors 'none'")
			} else {
				header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			}
			header.Set("X-Frame-Options", "DENY")
			if production {
				header.Set("Strict-Transport-Security", hsts)
			}
			return next(c)
		}
	}
}
