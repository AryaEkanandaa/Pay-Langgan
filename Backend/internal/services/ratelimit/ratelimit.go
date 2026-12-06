// Package ratelimit is the fixed-window request counter shared by every API
// instance. Buckets live in checkout_rate_limits; only a SHA-256 of the
// bucket key is stored, so e-mail addresses and IPs never reach the table.
package ratelimit

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// MaxWindow is the longest window a bucket may use. The maintenance job
// deletes buckets whose window started more than an hour ago
// (CheckoutService.RunMaintenance), so a longer window would reset early.
const MaxWindow = time.Hour

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Bucket is one counter: at most Limit requests per Window for Key.
type Bucket struct {
	Key    string
	Limit  int
	Window time.Duration
}

// Allow counts one request against key and reports whether it is within
// limit for the current window.
func Allow(ctx context.Context, db queryer, key string, limit int, window time.Duration) (bool, error) {
	if limit < 1 || window < time.Second || window > MaxWindow {
		return false, fmt.Errorf("invalid rate limit %d per %s", limit, window)
	}
	var requests int
	err := db.QueryRowContext(ctx, `INSERT INTO checkout_rate_limits(bucket_key,window_start,requests)
 VALUES($1,(NOW() AT TIME ZONE 'UTC'),1)
 ON CONFLICT(bucket_key) DO UPDATE SET
 requests=CASE WHEN checkout_rate_limits.window_start <= (NOW() AT TIME ZONE 'UTC')-$3::interval THEN 1 ELSE checkout_rate_limits.requests+1 END,
 window_start=CASE WHEN checkout_rate_limits.window_start <= (NOW() AT TIME ZONE 'UTC')-$3::interval THEN (NOW() AT TIME ZONE 'UTC') ELSE checkout_rate_limits.window_start END
 WHERE checkout_rate_limits.window_start <= (NOW() AT TIME ZONE 'UTC')-$3::interval OR checkout_rate_limits.requests < $2
 RETURNING requests`, HashKey(key), limit, fmt.Sprintf("%d seconds", int(window/time.Second))).Scan(&requests)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// AllowAll checks buckets in order and stops at the first one that is full,
// so a request refused by its first bucket does not use up the others.
func AllowAll(ctx context.Context, db queryer, buckets ...Bucket) (bool, error) {
	for _, bucket := range buckets {
		allowed, err := Allow(ctx, db, bucket.Key, bucket.Limit, bucket.Window)
		if err != nil || !allowed {
			return false, err
		}
	}
	return true, nil
}

// HashKey is the stored form of a bucket key.
func HashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}
