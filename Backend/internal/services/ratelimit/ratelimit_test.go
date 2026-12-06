package ratelimit

import (
	"context"
	"testing"
	"time"
)

func TestAllowRejectsWindowsTheCleanupWouldCut(t *testing.T) {
	for _, tc := range []struct {
		limit  int
		window time.Duration
	}{{0, time.Minute}, {5, 0}, {5, 2 * time.Hour}} {
		if _, err := Allow(context.Background(), nil, "k", tc.limit, tc.window); err == nil {
			t.Fatalf("limit %d per %s accepted", tc.limit, tc.window)
		}
	}
}

func TestHashKeyHidesTheKey(t *testing.T) {
	if got := HashKey("login:email:a@example.invalid"); len(got) != 64 || got == HashKey("login:email:b@example.invalid") {
		t.Fatalf("hash %q", got)
	}
}
