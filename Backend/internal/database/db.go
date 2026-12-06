package database

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"pay-langgan/internal/utils"
)

type DB struct {
	*sqlx.DB
	// stmts caches prepared statements for the RLS-scoped pools; nil disables
	// it. See stmt_cache.go.
	stmts *stmtCache
}

func New(host, port, user, password, dbname, sslmode string) (*DB, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s options='-c TimeZone=UTC'",
		dsnValue(host), dsnValue(port), dsnValue(user), dsnValue(password), dsnValue(dbname), dsnValue(sslmode),
	)

	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to connect database: %w", err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return &DB{DB: db}, nil
}

func (d *DB) Close() error {
	if d.stmts != nil {
		d.stmts.close()
	}
	return d.DB.Close()
}

// NewTenant creates a pool whose connections are permanently scoped to one
// authenticated business. It is intentionally not reused for another business.
// PostgreSQL sets app.business_id before any query, including queries that do
// not accept a context.Context and transactions opened inside repositories.
// maxOpen and maxIdle size the pool (config.TenantPools).
func NewTenant(host, port, user, password, dbname, sslmode, businessID string, maxOpen, maxIdle int) (*DB, error) {
	if !validScopeID(businessID) {
		return nil, fmt.Errorf("invalid business id for database scope")
	}
	db, err := newScoped(host, port, user, password, dbname, sslmode, "paylanggan_tenant", businessID)
	if err != nil {
		return nil, err
	}
	// Tenant pools are cached by business and evicted by the scope router when
	// the business is idle. Keep a small number of idle connections so the
	// queries of one request (for example the eight dashboard queries) reuse a
	// connection instead of opening a new PostgreSQL session for each query.
	// Idle connections are closed after a short time, so inactive businesses
	// do not hold connections.
	db.SetMaxOpenConns(maxOpen)
	db.SetMaxIdleConns(maxIdle)
	db.SetConnMaxIdleTime(2 * time.Minute)
	return db, nil
}

func NewIdentity(host, port, user, password, dbname, sslmode string) (*DB, error) {
	return newScoped(host, port, user, password, dbname, sslmode, "paylanggan_identity", "")
}

func NewResolver(host, port, user, password, dbname, sslmode string) (*DB, error) {
	return newScoped(host, port, user, password, dbname, sslmode, "paylanggan_resolver", "")
}

func NewWorker(host, port, user, password, dbname, sslmode string) (*DB, error) {
	return newScoped(host, port, user, password, dbname, sslmode, "paylanggan_worker", "")
}

func NewPlatform(host, port, user, password, dbname, sslmode string) (*DB, error) {
	return newScoped(host, port, user, password, dbname, sslmode, "paylanggan_platform", "")
}

func newScoped(host, port, user, password, dbname, sslmode, role, businessID string) (*DB, error) {
	if user == "" || password == "" {
		return nil, fmt.Errorf("RLS database credentials for %s are required", role)
	}
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s options='-c role=%s -c app.business_id=%s -c TimeZone=UTC'",
		dsnValue(host), dsnValue(port), dsnValue(user), dsnValue(password), dsnValue(dbname), dsnValue(sslmode), role, businessID,
	)
	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("connect tenant database: %w", err)
	}
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(1)
	// Prepared statements live on a connection; a longer lifetime keeps their
	// cached plans useful for longer.
	db.SetConnMaxLifetime(30 * time.Minute)
	var scopedID, timeZone string
	var superuser, bypassRLS, loginSuperuser, loginBypassRLS bool
	err = db.QueryRow(`SELECT current_setting('app.business_id', true), r.rolsuper, r.rolbypassrls,
		login.rolsuper, login.rolbypassrls
		FROM pg_roles r CROSS JOIN pg_roles login
		WHERE r.rolname=current_user AND login.rolname=session_user`).Scan(
		&scopedID, &superuser, &bypassRLS, &loginSuperuser, &loginBypassRLS)
	var actualRole string
	if roleErr := db.Get(&actualRole, `SELECT current_user`); roleErr != nil || actualRole != role {
		_ = db.Close()
		return nil, fmt.Errorf("database scope role is not active")
	}
	if tzErr := db.Get(&timeZone, `SELECT current_setting('TimeZone')`); tzErr != nil || timeZone != "UTC" {
		_ = db.Close()
		return nil, fmt.Errorf("database session time zone must be UTC")
	}
	if err != nil || scopedID != businessID || superuser || bypassRLS || loginSuperuser || loginBypassRLS {
		_ = db.Close()
		return nil, fmt.Errorf("tenant database role must enforce RLS and retain its business scope")
	}
	return &DB{DB: db, stmts: newStmtCache()}, nil
}

// dsnValue quotes a value for a key/value connection string so passwords or
// paths containing spaces, quotes or backslashes cannot change other settings.
// TIMESTAMP columns hold UTC wall-clock time, so every pool also forces
// TimeZone=UTC: NOW() and now() defaults then write UTC regardless of the
// database or role default.
func dsnValue(value string) string {
	if value != "" && !strings.ContainsAny(value, " '\\\t\r\n") {
		return value
	}
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(value) + "'"
}

// scopeIDPattern limits a business id to characters that are safe inside the
// connection's options string. Businesses created by sign-up use UUIDs, but
// seeded or imported businesses may use other ids (for example the demo
// business "demo_dropin_..."), so the format itself is not enforced here.
var scopeIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func validScopeID(id string) bool {
	return utils.IsID(id) || scopeIDPattern.MatchString(id)
}
