package database

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// maxCachedStatements bounds the cache for queries built at runtime, so an
// unexpected stream of distinct SQL strings cannot grow it without limit.
const maxCachedStatements = 500

// stmtCache keeps one prepared statement per SQL string.
//
// Why: every table is protected by row-level security. PostgreSQL expands the
// RLS policies (several nested EXISTS joins) into each query, so *planning* a
// dashboard query takes 3–80 ms while executing it takes under 5 ms. Queries
// sent without preparing are planned again on every call. A prepared
// statement keeps its plan on the connection, and after a few executions
// PostgreSQL reuses a generic plan, which removes most of that cost.
//
// database/sql prepares each statement lazily on every pooled connection that
// runs it, so this works with the connection pool and with RLS scoping, which
// is fixed per connection.
type stmtCache struct {
	mu    sync.RWMutex
	stmts map[string]*sqlx.Stmt
	// skip holds queries PostgreSQL refused to prepare (for example several
	// statements in one string), so they are not prepared again on every call.
	skip map[string]struct{}
}

func newStmtCache() *stmtCache {
	return &stmtCache{stmts: make(map[string]*sqlx.Stmt), skip: make(map[string]struct{})}
}

func (c *stmtCache) get(ctx context.Context, db *sqlx.DB, query string) *sqlx.Stmt {
	c.mu.RLock()
	stmt := c.stmts[query]
	_, skipped := c.skip[query]
	full := len(c.stmts)+len(c.skip) >= maxCachedStatements
	c.mu.RUnlock()
	if stmt != nil || skipped || full {
		return stmt
	}
	prepared, err := db.PreparexContext(ctx, query)
	if err != nil {
		var pqErr *pq.Error
		if ctx.Err() == nil && errors.As(err, &pqErr) {
			c.mu.Lock()
			if len(c.stmts)+len(c.skip) < maxCachedStatements {
				c.skip[query] = struct{}{}
			}
			c.mu.Unlock()
		}
		// Let the normal call report the error with its usual message.
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing := c.stmts[query]; existing != nil {
		_ = prepared.Close()
		return existing
	}
	if len(c.stmts)+len(c.skip) >= maxCachedStatements {
		_ = prepared.Close()
		return nil
	}
	c.stmts[query] = prepared
	return prepared
}

func (c *stmtCache) drop(query string, stmt *sqlx.Stmt) {
	c.mu.Lock()
	if c.stmts[query] == stmt {
		delete(c.stmts, query)
	}
	c.mu.Unlock()
	_ = stmt.Close()
}

func (c *stmtCache) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for query, stmt := range c.stmts {
		_ = stmt.Close()
		delete(c.stmts, query)
	}
}

// stalePlan reports errors raised when a cached statement no longer matches
// the schema, for example after a migration added a column to a table used by
// SELECT *. PostgreSQL raises them before running the statement, so the call
// can safely be repeated without the cache.
func stalePlan(err error) bool {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch pqErr.Code {
		case "0A000": // feature_not_supported: cached plan must not change result type
			return strings.Contains(pqErr.Message, "cached plan")
		case "26000": // invalid_sql_statement_name: prepared statement does not exist
			return true
		}
	}
	return false
}

// The methods below shadow the sqlx methods most used by repositories. They
// behave the same, but run through the statement cache when it is enabled.

func (d *DB) GetContext(ctx context.Context, dest interface{}, query string, args ...interface{}) error {
	if d.stmts != nil {
		if stmt := d.stmts.get(ctx, d.DB, query); stmt != nil {
			err := stmt.GetContext(ctx, dest, args...)
			if !stalePlan(err) {
				return err
			}
			d.stmts.drop(query, stmt)
		}
	}
	return d.DB.GetContext(ctx, dest, query, args...)
}

func (d *DB) Get(dest interface{}, query string, args ...interface{}) error {
	return d.GetContext(context.Background(), dest, query, args...)
}

func (d *DB) SelectContext(ctx context.Context, dest interface{}, query string, args ...interface{}) error {
	if d.stmts != nil {
		if stmt := d.stmts.get(ctx, d.DB, query); stmt != nil {
			err := stmt.SelectContext(ctx, dest, args...)
			if !stalePlan(err) {
				return err
			}
			d.stmts.drop(query, stmt)
		}
	}
	return d.DB.SelectContext(ctx, dest, query, args...)
}

func (d *DB) Select(dest interface{}, query string, args ...interface{}) error {
	return d.SelectContext(context.Background(), dest, query, args...)
}

func (d *DB) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	if d.stmts != nil {
		if stmt := d.stmts.get(ctx, d.DB, query); stmt != nil {
			result, err := stmt.ExecContext(ctx, args...)
			if !stalePlan(err) {
				return result, err
			}
			d.stmts.drop(query, stmt)
		}
	}
	return d.DB.ExecContext(ctx, query, args...)
}

func (d *DB) Exec(query string, args ...interface{}) (sql.Result, error) {
	return d.ExecContext(context.Background(), query, args...)
}
