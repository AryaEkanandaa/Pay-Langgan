package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/labstack/echo/v4"
	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/services/billing"
	"pay-langgan/internal/utils"
)

type tenantApp struct {
	db  *database.DB
	app *echo.Echo
	// active counts requests currently served by this tenant; lastUsed holds
	// the Unix time in nanoseconds of the last request. Both are read by the
	// evictor while holding scopeRouter.mu.
	active   atomic.Int64
	lastUsed atomic.Int64
}

func (t *tenantApp) touch() { t.lastUsed.Store(time.Now().UnixNano()) }

// tenantBuild lets concurrent requests for the same new business wait for one
// pool to be created instead of each opening its own.
type tenantBuild struct {
	done chan struct{}
	err  error
}

// errTenantPoolsFull is returned when hardMaxTenants pools are open and all
// of them are serving requests, so no pool can be closed to make room.
var errTenantPoolsFull = errors.New("all tenant database pools are busy")

// A tenant app owns a pool whose startup options permanently bind every
// connection to one business. Pools are never reassigned to another business.
// Idle pools are closed after idleTTL. Opening a pool beyond maxTenants first
// closes the least recently used idle pool; busy pools are kept, so the count
// may grow past maxTenants under load, but never past hardMaxTenants. Then a
// request for another business gets 503 until a pool is free, so memory and
// PostgreSQL connections stay bounded however many businesses send requests.
type scopeRouter struct {
	cfg      *config.Config
	resolver *database.DB
	// billing is the worker pool used for PayLanggan subscription writes.
	billing    *database.DB
	shared     *sharedDeps
	identity   http.Handler
	worker     http.Handler
	platform   http.Handler
	mu         sync.Mutex
	tenants    map[string]*tenantApp
	building   map[string]*tenantBuild
	idleTTL    time.Duration
	maxTenants int
	// hardMaxTenants counts open pools and pools being opened.
	hardMaxTenants int
	pools          config.TenantPools
	stop           chan struct{}
	stopOnce       sync.Once
	// newTenant is replaceable in tests.
	newTenant func(businessID string) (*tenantApp, error)
}

func newScopeRouter(cfg *config.Config, resolver, billing *database.DB, shared *sharedDeps, identity, worker, platform http.Handler) *scopeRouter {
	pools := cfg.TenantPools.Effective()
	s := &scopeRouter{cfg: cfg, resolver: resolver, billing: billing, shared: shared, identity: identity, worker: worker,
		platform: platform, tenants: make(map[string]*tenantApp), building: make(map[string]*tenantBuild),
		idleTTL: pools.IdleTTL, maxTenants: pools.Max, hardMaxTenants: pools.HardMax, pools: pools,
		stop: make(chan struct{})}
	s.newTenant = s.openTenant
	go s.evictLoop()
	return s
}

func (s *scopeRouter) close() {
	s.stopOnce.Do(func() { close(s.stop) })
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, tenant := range s.tenants {
		closeTenants([]*tenantApp{tenant})
		delete(s.tenants, id)
	}
}

func (s *scopeRouter) openTenant(businessID string) (*tenantApp, error) {
	db, err := database.NewTenant(s.cfg.DBHost, s.cfg.DBPort, s.cfg.RLSTenantDBUser, s.cfg.RLSTenantDBPassword, s.cfg.DBName, s.cfg.DBSSLMode, businessID,
		s.pools.MaxOpenConns, s.pools.MaxIdleConns)
	if err != nil {
		return nil, err
	}
	app, err := buildApp(s.cfg, db, s.billing, s.shared)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &tenantApp{db: db, app: app}, nil
}

// acquire returns the tenant app and marks one request as active. The caller
// must call release when the request is finished. The database connection is
// opened outside the router lock, so a slow new tenant does not block requests
// of other businesses.
func (s *scopeRouter) acquire(businessID string) (*tenantApp, error) {
	for {
		s.mu.Lock()
		if tenant, ok := s.tenants[businessID]; ok {
			tenant.active.Add(1)
			tenant.touch()
			s.mu.Unlock()
			return tenant, nil
		}
		if pending, ok := s.building[businessID]; ok {
			s.mu.Unlock()
			<-pending.done
			if pending.err != nil {
				return nil, pending.err
			}
			continue
		}
		// Make room before opening: close idle pools down to maxTenants,
		// and refuse when even then the hard limit is reached.
		evicted := s.makeRoomLocked()
		if len(s.tenants)+len(s.building) >= s.hardMaxTenants {
			s.mu.Unlock()
			closeTenants(evicted)
			return nil, errTenantPoolsFull
		}
		pending := &tenantBuild{done: make(chan struct{})}
		s.building[businessID] = pending
		s.mu.Unlock()
		closeTenants(evicted)

		tenant, err := s.newTenant(businessID)

		evicted = nil
		s.mu.Lock()
		delete(s.building, businessID)
		if err == nil {
			tenant.touch()
			evicted = s.makeRoomLocked()
			s.tenants[businessID] = tenant
		}
		pending.err = err
		s.mu.Unlock()
		close(pending.done)
		closeTenants(evicted)
		if err != nil {
			return nil, err
		}
	}
}

func (s *scopeRouter) release(tenant *tenantApp) {
	tenant.touch()
	tenant.active.Add(-1)
}

// makeRoomLocked removes the least recently used idle tenants while open and
// opening pools reach maxTenants. Busy tenants are never removed, so the
// count may exceed maxTenants under load, up to hardMaxTenants (acquire).
func (s *scopeRouter) makeRoomLocked() []*tenantApp {
	var evicted []*tenantApp
	for len(s.tenants)+len(s.building) >= s.maxTenants {
		oldestID := ""
		var oldest int64
		for id, tenant := range s.tenants {
			if tenant.active.Load() != 0 {
				continue
			}
			if last := tenant.lastUsed.Load(); oldestID == "" || last < oldest {
				oldestID, oldest = id, last
			}
		}
		if oldestID == "" {
			break
		}
		evicted = append(evicted, s.tenants[oldestID])
		delete(s.tenants, oldestID)
	}
	return evicted
}

func (s *scopeRouter) evictIdle(now time.Time) int {
	cutoff := now.Add(-s.idleTTL).UnixNano()
	var evicted []*tenantApp
	s.mu.Lock()
	for id, tenant := range s.tenants {
		if tenant.active.Load() == 0 && tenant.lastUsed.Load() < cutoff {
			evicted = append(evicted, tenant)
			delete(s.tenants, id)
		}
	}
	s.mu.Unlock()
	closeTenants(evicted)
	return len(evicted)
}

func (s *scopeRouter) evictLoop() {
	interval := s.idleTTL / 2
	if interval > time.Minute {
		interval = time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stop:
			return
		case now := <-ticker.C:
			if n := s.evictIdle(now); n > 0 {
				log.Printf("closed %d idle tenant database pool(s)", n)
			}
		}
	}
}

func closeTenants(tenants []*tenantApp) {
	for _, tenant := range tenants {
		if tenant.db != nil {
			_ = tenant.db.Close()
		}
	}
}

func (s *scopeRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		s.identity.ServeHTTP(w, r)
		return
	}
	app, businessID, err := s.resolve(r)
	if err != nil {
		status := http.StatusUnauthorized
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		// Requests rejected here never reach an Echo app, so log them
		// ourselves; otherwise the cause is invisible in the server log.
		log.Printf("scope router: %s %s rejected with %d: %v", r.Method, utils.RedactPath(r.URL.Path), status, err)
		message := "Sesi tidak valid. Silakan masuk kembali."
		if status == http.StatusNotFound {
			message = "Data tidak ditemukan."
		}
		writeRouterError(w, status, message)
		return
	}
	if businessID != "" {
		started := time.Now()
		tenant, err := s.acquire(businessID)
		if errors.Is(err, errTenantPoolsFull) {
			log.Printf("scope router: %s %s: refused, %d tenant database pools are all busy",
				r.Method, utils.RedactPath(r.URL.Path), s.hardMaxTenants)
			writeTenantPoolsFull(w)
			return
		}
		if err != nil {
			log.Printf("scope router: %s %s: tenant database for business %s unavailable after %s: %v",
				r.Method, utils.RedactPath(r.URL.Path), businessID, time.Since(started).Round(time.Millisecond), err)
			writeRouterError(w, http.StatusServiceUnavailable, "Layanan sedang tidak tersedia. Coba lagi beberapa saat lagi.")
			return
		}
		defer s.release(tenant)
		app = tenant.app
	}
	app.ServeHTTP(w, r)
}

// writeRouterError answers requests the router rejects before they reach an
// Echo app. It sends the same CORS header as the Echo CORS middleware (allow
// all origins), otherwise the browser hides the response and the frontend
// sees a network error instead of 401, so it cannot sign out an expired session.
func writeRouterError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "message": message})
}

// writeTenantPoolsFull answers a request refused with errTenantPoolsFull.
// The pools free up as soon as running requests finish, so the client may
// retry shortly.
func writeTenantPoolsFull(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
	writeRouterError(w, http.StatusServiceUnavailable, "Server sedang melayani terlalu banyak bisnis sekaligus. Coba lagi beberapa detik lagi.")
}

func tokenDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (s *scopeRouter) lookup(r *http.Request, query string, args ...interface{}) (string, error) {
	var id string
	err := s.resolver.GetContext(r.Context(), &id, query, args...)
	return id, err
}

func (s *scopeRouter) resolve(r *http.Request) (http.Handler, string, error) {
	path := strings.Trim(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	if r.URL.Path == "/health" || strings.HasPrefix(r.URL.Path, "/public-assets/") {
		return s.identity, "", nil
	}
	if len(parts) < 3 || parts[0] != "api" || parts[1] != "v1" {
		return s.identity, "", nil
	}
	switch parts[2] {
	case "signup", "login", "forgot-password", "reset-password", "public":
		return s.identity, "", nil
	case "logout":
		// Ending a session writes user_sessions, which only the identity
		// pool may change. The token is still checked by the app.
		return s.identity, "", nil
	case "checkout":
		if len(parts) < 4 {
			return nil, "", fmt.Errorf("missing checkout token")
		}
		hash := tokenDigest(parts[3])
		id, err := s.lookup(r, `SELECT business_id FROM checkout_sessions WHERE public_token_hash=$1
 UNION ALL SELECT cs.business_id FROM portal_checkout_access pa JOIN checkout_sessions cs ON cs.id=pa.checkout_id WHERE pa.token_hash=$1 AND pa.expires_at>NOW()
 UNION ALL SELECT business_id FROM trial_card_sessions WHERE public_token_hash=$1 LIMIT 1`, hash)
		return nil, id, err
	case "invoice-emails":
		if len(parts) < 4 {
			return nil, "", fmt.Errorf("missing invoice token")
		}
		hash := tokenDigest(parts[3])
		id, err := s.lookup(r, `SELECT business_id FROM email_deliveries WHERE public_token_hash=$1 AND expires_at>NOW()`, hash)
		return nil, id, err
	case "email-unsubscribe":
		if len(parts) < 4 {
			return nil, "", fmt.Errorf("missing unsubscribe token")
		}
		deliveryID, ok := billing.ParseUnsubscribeToken(s.cfg.JWTSecret, parts[3])
		if !ok {
			return nil, "", fmt.Errorf("invalid unsubscribe token")
		}
		id, err := s.lookup(r, `SELECT business_id FROM email_deliveries WHERE id=$1 AND event_type<>'invoice_issued'`, deliveryID)
		return nil, id, err
	case "portal":
		if len(parts) < 4 {
			return nil, "", fmt.Errorf("missing site id")
		}
		id, err := s.lookup(r, `SELECT business_id FROM merchant_embed_sites WHERE public_id=$1 AND revoked_at IS NULL`, parts[3])
		return nil, id, err
	case "embed":
		if len(parts) < 5 || parts[3] != "sites" {
			return nil, "", fmt.Errorf("unknown embed route")
		}
		id, err := s.lookup(r, `SELECT business_id FROM merchant_embed_sites WHERE public_id=$1 AND revoked_at IS NULL`, parts[4])
		return nil, id, err
	case "integrations":
		if len(parts) < 4 || parts[3] != "orders" {
			break
		}
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !strings.HasPrefix(key, "pl_sk_") || len(key) < 40 || len(key) > 100 {
			return nil, "", fmt.Errorf("invalid merchant key")
		}
		id, err := s.lookup(r, `SELECT business_id FROM merchant_api_keys WHERE key_hash=$1 AND revoked_at IS NULL`, tokenDigest(key))
		return nil, id, err
	case "webhooks":
		if len(parts) < 5 {
			return nil, "", fmt.Errorf("unknown webhook route")
		}
		if parts[3] == "business-gateways" {
			id, err := s.lookup(r, `SELECT business_id FROM business_payment_gateways WHERE webhook_id=$1`, parts[4])
			return nil, id, err
		}
		// Mail provider events (bounces, complaints) are platform-wide.
		if parts[3] == "email" && (parts[4] == "ses" || parts[4] == "brevo") {
			return s.worker, "", nil
		}
		if parts[3] == "xendit" && parts[4] == "platform-payment-sessions" {
			return s.worker, "", nil
		}
		if parts[3] == "xendit" && parts[4] == "payment-sessions" {
			body, err := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
			if err != nil || len(body) > (1<<20) {
				return nil, "", fmt.Errorf("invalid webhook body")
			}
			r.Body = io.NopCloser(strings.NewReader(string(body)))
			var event struct {
				Data struct {
					ReferenceID string `json:"reference_id"`
				} `json:"data"`
			}
			if json.Unmarshal(body, &event) != nil {
				return nil, "", fmt.Errorf("invalid webhook data")
			}
			if strings.HasPrefix(event.Data.ReferenceID, "platform_") {
				return s.worker, "", nil
			}
			id, err := s.lookup(r, `SELECT business_id FROM checkout_sessions WHERE reference_id=$1
 UNION ALL SELECT business_id FROM trial_card_sessions WHERE reference_id=$1 LIMIT 1`, event.Data.ReferenceID)
			return nil, id, err
		}
	}
	// JWT is only a routing hint here. The tenant app validates the session and
	// role again before running any protected endpoint.
	value := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	claims, err := utils.ParseToken(s.cfg.JWTSecret, value)
	if err != nil {
		return nil, "", err
	}
	if claims.BusinessID == "" && claims.Role == "super_admin" {
		return s.platform, "", nil
	}
	if claims.BusinessID == "" {
		return nil, "", fmt.Errorf("missing tenant")
	}
	return nil, claims.BusinessID, nil
}
