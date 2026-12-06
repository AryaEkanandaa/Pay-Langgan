package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// TenantPools sizes the per-business database pools of the API
// (cmd/api scope router). Each business that sends requests gets its own
// pool, bound to that business by the paylanggan_tenant role.
type TenantPools struct {
	// IdleTTL closes a pool that served no request for this long.
	IdleTTL time.Duration
	// Max is how many pools are kept: opening another first closes the
	// least recently used idle pool.
	Max int
	// HardMax is the most pools that may exist at once. When that many are
	// open and none is idle, a request for another business is answered with
	// 503 instead of opening one more pool.
	HardMax int
	// MaxOpenConns and MaxIdleConns apply to each pool. HardMax*MaxOpenConns
	// bounds the PostgreSQL connections the tenant pools can hold.
	MaxOpenConns int
	MaxIdleConns int
}

// DefaultTenantPools are used for unset or (outside production) invalid values.
var DefaultTenantPools = TenantPools{IdleTTL: 10 * time.Minute, Max: 50, HardMax: 100, MaxOpenConns: 3, MaxIdleConns: 2}

// DefaultMidtransTrialAuthAmount (rupiah) is held to verify a Midtrans trial card.
const DefaultMidtransTrialAuthAmount = 10000

// The hold is cancelled right away, but some banks (BNI, Mandiri) keep it until
// it expires after 7-8 days, so it must stay small.
const minMidtransTrialAuthAmount, maxMidtransTrialAuthAmount = 1000, 1000000

func midtransTrialAuthAmountValid(amount int) bool {
	return amount >= minMidtransTrialAuthAmount && amount <= maxMidtransTrialAuthAmount
}

// MidtransTrialAuthAmountOrDefault returns the configured amount, or the
// default for an invalid value (production refuses to start with one).
func (c *Config) MidtransTrialAuthAmountOrDefault() int64 {
	if midtransTrialAuthAmountValid(c.MidtransTrialAuthAmount) {
		return int64(c.MidtransTrialAuthAmount)
	}
	return DefaultMidtransTrialAuthAmount
}

// invalidSetting marks an environment value that could not be read, so
// Validate can report it instead of silently using the default.
const invalidSetting = -1

func loadTenantPools() TenantPools {
	d := DefaultTenantPools
	return TenantPools{
		IdleTTL:      strictDuration("TENANT_POOL_IDLE_TTL", d.IdleTTL),
		Max:          strictInt("TENANT_POOL_MAX", d.Max),
		HardMax:      strictInt("TENANT_POOL_HARD_MAX", d.HardMax),
		MaxOpenConns: strictInt("TENANT_POOL_MAX_OPEN_CONNS", d.MaxOpenConns),
		MaxIdleConns: strictInt("TENANT_POOL_MAX_IDLE_CONNS", d.MaxIdleConns),
	}
}

func strictInt(key string, fallback int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return invalidSetting
	}
	return value
}

func strictDuration(key string, fallback time.Duration) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return invalidSetting
	}
	return value
}

// problems lists every setting that is out of range.
func (p TenantPools) problems() []string {
	var list []string
	if p.IdleTTL <= 0 {
		list = append(list, "TENANT_POOL_IDLE_TTL must be a positive duration such as 10m")
	}
	if p.Max < 1 {
		list = append(list, "TENANT_POOL_MAX must be a whole number of at least 1")
	}
	if p.HardMax < 1 || p.HardMax < p.Max {
		list = append(list, fmt.Sprintf("TENANT_POOL_HARD_MAX must be a whole number of at least TENANT_POOL_MAX (%d)", p.Max))
	}
	if p.MaxOpenConns < 1 {
		list = append(list, "TENANT_POOL_MAX_OPEN_CONNS must be a whole number of at least 1")
	}
	if p.MaxIdleConns < 0 || (p.MaxOpenConns >= 1 && p.MaxIdleConns > p.MaxOpenConns) {
		list = append(list, "TENANT_POOL_MAX_IDLE_CONNS must be between 0 and TENANT_POOL_MAX_OPEN_CONNS")
	}
	return list
}

// Effective returns the settings with every invalid value replaced by its
// default, keeping HardMax at least Max. Production refuses to start with
// invalid values (Validate); elsewhere they are only warned about.
func (p TenantPools) Effective() TenantPools {
	d := DefaultTenantPools
	if p.IdleTTL <= 0 {
		p.IdleTTL = d.IdleTTL
	}
	if p.Max < 1 {
		p.Max = d.Max
	}
	if p.HardMax < 1 {
		p.HardMax = d.HardMax
	}
	if p.HardMax < p.Max {
		p.HardMax = p.Max
	}
	if p.MaxOpenConns < 1 {
		p.MaxOpenConns = d.MaxOpenConns
	}
	if p.MaxIdleConns < 0 || p.MaxIdleConns > p.MaxOpenConns {
		p.MaxIdleConns = min(d.MaxIdleConns, p.MaxOpenConns)
	}
	return p
}
