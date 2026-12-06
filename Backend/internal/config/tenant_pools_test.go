package config

import (
	"strings"
	"testing"
	"time"
)

func TestTenantPoolsFromEnvironment(t *testing.T) {
	t.Setenv("TENANT_POOL_IDLE_TTL", "5m")
	t.Setenv("TENANT_POOL_MAX", "20")
	t.Setenv("TENANT_POOL_HARD_MAX", "40")
	t.Setenv("TENANT_POOL_MAX_OPEN_CONNS", "4")
	t.Setenv("TENANT_POOL_MAX_IDLE_CONNS", "1")
	got := loadTenantPools()
	want := TenantPools{IdleTTL: 5 * time.Minute, Max: 20, HardMax: 40, MaxOpenConns: 4, MaxIdleConns: 1}
	if got != want || len(got.problems()) != 0 || got.Effective() != want {
		t.Fatalf("got %+v problems %v", got, got.problems())
	}
}

func TestTenantPoolsUnsetUsesDefaults(t *testing.T) {
	for _, key := range []string{"TENANT_POOL_IDLE_TTL", "TENANT_POOL_MAX", "TENANT_POOL_HARD_MAX", "TENANT_POOL_MAX_OPEN_CONNS", "TENANT_POOL_MAX_IDLE_CONNS"} {
		t.Setenv(key, "")
	}
	if got := loadTenantPools(); got != DefaultTenantPools {
		t.Fatalf("defaults: %+v", got)
	}
}

func TestTenantPoolsInvalidValues(t *testing.T) {
	t.Setenv("TENANT_POOL_IDLE_TTL", "ten minutes")
	t.Setenv("TENANT_POOL_MAX", "abc")
	t.Setenv("TENANT_POOL_HARD_MAX", "0")
	t.Setenv("TENANT_POOL_MAX_OPEN_CONNS", "2")
	t.Setenv("TENANT_POOL_MAX_IDLE_CONNS", "5")
	pools := loadTenantPools()
	joined := strings.Join(pools.problems(), "; ")
	for _, key := range []string{"TENANT_POOL_IDLE_TTL", "TENANT_POOL_MAX ", "TENANT_POOL_HARD_MAX", "TENANT_POOL_MAX_IDLE_CONNS"} {
		if !strings.Contains(joined, key) {
			t.Fatalf("%s not reported: %s", key, joined)
		}
	}
	effective := pools.Effective()
	if effective.IdleTTL != DefaultTenantPools.IdleTTL || effective.Max != DefaultTenantPools.Max ||
		effective.HardMax != DefaultTenantPools.HardMax || effective.MaxOpenConns != 2 || effective.MaxIdleConns != 2 {
		t.Fatalf("effective: %+v", effective)
	}
	if len(effective.problems()) != 0 {
		t.Fatalf("effective settings still invalid: %v", effective.problems())
	}
}

func TestTenantPoolsHardMaxBelowMax(t *testing.T) {
	pools := TenantPools{IdleTTL: time.Minute, Max: 30, HardMax: 10, MaxOpenConns: 3, MaxIdleConns: 2}
	if !strings.Contains(strings.Join(pools.problems(), ";"), "TENANT_POOL_HARD_MAX") {
		t.Fatal("hard limit below the soft limit accepted")
	}
	if pools.Effective().HardMax != 30 {
		t.Fatalf("effective hard limit: %d", pools.Effective().HardMax)
	}
	cfg := validProductionConfig()
	cfg.TenantPools = pools
	if _, err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "TENANT_POOL_HARD_MAX") {
		t.Fatalf("production accepted invalid pools: %v", err)
	}
}
