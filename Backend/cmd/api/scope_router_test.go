package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testRouter(maxTenants int, ttl time.Duration, build func(string) (*tenantApp, error)) *scopeRouter {
	s := &scopeRouter{tenants: map[string]*tenantApp{}, building: map[string]*tenantBuild{},
		idleTTL: ttl, maxTenants: maxTenants, stop: make(chan struct{})}
	s.newTenant = build
	return s
}

func TestAcquireBuildsOneTenantForConcurrentRequests(t *testing.T) {
	var builds atomic.Int32
	s := testRouter(10, time.Minute, func(string) (*tenantApp, error) {
		builds.Add(1)
		time.Sleep(20 * time.Millisecond)
		return &tenantApp{}, nil
	})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tenant, err := s.acquire("b1")
			if err != nil {
				t.Error(err)
				return
			}
			s.release(tenant)
		}()
	}
	wg.Wait()
	if builds.Load() != 1 {
		t.Fatalf("expected one pool, built %d", builds.Load())
	}
}

func TestAcquireReturnsBuildErrorAndRetriesLater(t *testing.T) {
	fail := true
	s := testRouter(10, time.Minute, func(string) (*tenantApp, error) {
		if fail {
			return nil, errors.New("database down")
		}
		return &tenantApp{}, nil
	})
	if _, err := s.acquire("b1"); err == nil {
		t.Fatal("expected error")
	}
	fail = false
	tenant, err := s.acquire("b1")
	if err != nil {
		t.Fatal(err)
	}
	s.release(tenant)
}

func TestEvictIdleKeepsBusyAndRecentTenants(t *testing.T) {
	s := testRouter(10, time.Minute, func(string) (*tenantApp, error) { return &tenantApp{}, nil })
	busy, _ := s.acquire("busy")
	idle, _ := s.acquire("idle")
	s.release(idle)
	recent, _ := s.acquire("recent")
	s.release(recent)
	old := time.Now().Add(-2 * time.Minute).UnixNano()
	busy.lastUsed.Store(old)
	idle.lastUsed.Store(old)

	if n := s.evictIdle(time.Now()); n != 1 {
		t.Fatalf("expected 1 evicted tenant, got %d", n)
	}
	if _, ok := s.tenants["idle"]; ok {
		t.Fatal("idle tenant should be closed")
	}
	if _, ok := s.tenants["busy"]; !ok {
		t.Fatal("busy tenant must stay open")
	}
	if _, ok := s.tenants["recent"]; !ok {
		t.Fatal("recently used tenant must stay open")
	}
	s.release(busy)
}

func TestMaxTenantsEvictsLeastRecentlyUsedIdleTenant(t *testing.T) {
	s := testRouter(2, time.Hour, func(string) (*tenantApp, error) { return &tenantApp{}, nil })
	a, _ := s.acquire("a")
	s.release(a)
	a.lastUsed.Store(1)
	b, _ := s.acquire("b")
	s.release(b)
	c, _ := s.acquire("c")
	s.release(c)
	if _, ok := s.tenants["a"]; ok {
		t.Fatal("least recently used tenant should be evicted")
	}
	if len(s.tenants) != 2 {
		t.Fatalf("expected 2 cached tenants, got %d", len(s.tenants))
	}
}

func TestMaxTenantsNeverEvictsBusyTenant(t *testing.T) {
	s := testRouter(1, time.Hour, func(string) (*tenantApp, error) { return &tenantApp{}, nil })
	a, _ := s.acquire("a")
	b, _ := s.acquire("b")
	if _, ok := s.tenants["a"]; !ok {
		t.Fatal("busy tenant must not be evicted")
	}
	s.release(a)
	s.release(b)
}

func TestRouterErrorsAreReadableByBrowsers(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeRouterError(recorder, http.StatusUnauthorized, "request cannot be resolved")
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", recorder.Code)
	}
	if recorder.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("missing CORS header: the browser would hide the 401 from the frontend")
	}
	if !strings.Contains(recorder.Body.String(), `"success":false`) {
		t.Fatalf("unexpected body %s", recorder.Body.String())
	}
}
