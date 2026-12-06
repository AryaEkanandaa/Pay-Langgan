package database

import (
	"context"
	"database/sql/driver"
	"fmt"
	"time"
)

// TryAdvisoryLock takes the session-level advisory lock key on a connection
// set aside from the pool, without waiting. ok is false when another session
// (another replica) holds it. The caller must call release when done; release
// unlocks on the same connection and returns it to the pool. Should unlocking
// fail, the connection is discarded instead, which ends the session and with
// it the lock, so a lock is never left behind in a pooled connection.
func (db *DB) TryAdvisoryLock(ctx context.Context, key int64) (release func(), ok bool, err error) {
	conn, err := db.Connx(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("advisory lock connection: %w", err)
	}
	if err = conn.GetContext(ctx, &ok, `SELECT pg_try_advisory_lock($1)`, key); err != nil {
		discard(conn.Raw)
		conn.Close()
		return nil, false, fmt.Errorf("try advisory lock: %w", err)
	}
	if !ok {
		conn.Close()
		return nil, false, nil
	}
	return func() {
		// The job's context may already be cancelled (shutdown, timeout); the
		// unlock must still run.
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		var unlocked bool
		if err := conn.GetContext(unlockCtx, &unlocked, `SELECT pg_advisory_unlock($1)`, key); err != nil || !unlocked {
			discard(conn.Raw)
		}
		conn.Close()
	}, true, nil
}

// discard marks a connection bad so database/sql closes it instead of
// returning it to the pool.
func discard(raw func(func(driverConn any) error) error) {
	_ = raw(func(any) error { return driver.ErrBadConn })
}
