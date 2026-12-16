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
		idleTTL: ttl, maxTenants: maxTenants, hardMaxTenants: 100 * maxTenants, stop: make(chan struct{})}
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

func TestHardMaxRefusesWhenEveryPoolIsBusy(t *testing.T) {
	var builds atomic.Int32
	s := testRouter(1, time.Hour, func(string) (*tenantApp, error) {
		builds.Add(1)
		return &tenantApp{}, nil
	})
	s.hardMaxTenants = 2
	a, err := s.acquire("a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.acquire("b")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.acquire("c"); !errors.Is(err, errTenantPoolsFull) {
		t.Fatalf("third pool with two busy and a hard limit of 2: %v", err)
	}
	if builds.Load() != 2 || len(s.tenants) != 2 {
		t.Fatalf("refused request opened a pool: builds=%d pools=%d", builds.Load(), len(s.tenants))
	}
	// A business that already has a pool is still served.
	again, err := s.acquire("a")
	if err != nil {
		t.Fatal(err)
	}
	s.release(again)
	// Once a pool is idle it is closed to make room.
	s.release(a)
	c, err := s.acquire("c")
	if err != nil {
		t.Fatalf("idle pool not evicted for a new business: %v", err)
	}
	if _, ok := s.tenants["a"]; ok || len(s.tenants) > s.hardMaxTenants {
		t.Fatalf("pools after eviction: %d, a kept=%v", len(s.tenants), ok)
	}
	s.release(b)
	s.release(c)
}

func TestHardMaxCountsPoolsBeingOpened(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	s := testRouter(1, time.Hour, func(string) (*tenantApp, error) {
		close(started)
		<-finish
		return &tenantApp{}, nil
	})
	s.hardMaxTenants = 1
	done := make(chan error, 1)
	go func() {
		tenant, err := s.acquire("slow")
		if err == nil {
			s.release(tenant)
		}
		done <- err
	}()
	<-started
	if _, err := s.acquire("other"); !errors.Is(err, errTenantPoolsFull) {
		t.Fatalf("pool opened while the limit is taken by one being opened: %v", err)
	}
	close(finish)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestTenantPoolsFullAnswer(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeTenantPoolsFull(recorder)
	if recorder.Code != http.StatusServiceUnavailable || recorder.Header().Get("Retry-After") == "" ||
		recorder.Header().Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(recorder.Body.String(), "Coba lagi") {
		t.Fatalf("answer: %d %v %s", recorder.Code, recorder.Header(), recorder.Body.String())
	}
}

func TestMailProviderWebhooksUseWorkerPool(t *testing.T) {
	worker := http.NewServeMux()
	s := &scopeRouter{worker: worker}
	for _, provider := range []string{"ses", "brevo"} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/email/"+provider, nil)
		if handler, businessID, err := s.resolve(r); err != nil || businessID != "" || handler != http.Handler(worker) {
			t.Errorf("%s: business %q, error %v", provider, businessID, err)
		}
	}
}
