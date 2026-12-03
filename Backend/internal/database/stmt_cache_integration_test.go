package database

import (
	"context"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
)

// Runs only when PAYLANGGAN_STMT_TEST_DSN points to a disposable database.
func TestStmtCacheAgainstPostgres(t *testing.T) {
	dsn := os.Getenv("PAYLANGGAN_STMT_TEST_DSN")
	if dsn == "" {
		t.Skip("PAYLANGGAN_STMT_TEST_DSN is not set")
	}
	raw, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db := &DB{DB: raw, stmts: newStmtCache()}
	defer db.Close()
	ctx := context.Background()
	if _, err := db.Exec(`DROP TABLE IF EXISTS stmt_cache_probe; CREATE TABLE stmt_cache_probe (id INT, name TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, ok := db.stmts.skip[`DROP TABLE IF EXISTS stmt_cache_probe; CREATE TABLE stmt_cache_probe (id INT, name TEXT)`]; !ok {
		t.Fatal("multi-statement query should be remembered as not preparable")
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO stmt_cache_probe VALUES ($1,$2)`, 1, "a"); err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		ID   int    `db:"id"`
		Name string `db:"name"`
	}
	query := `SELECT * FROM stmt_cache_probe WHERE id >= $1`
	for i := 0; i < 7; i++ {
		rows = nil
		if err := db.Select(&rows, query, 0); err != nil || len(rows) != 1 {
			t.Fatalf("select %d: %v %v", i, rows, err)
		}
	}
	// A migration that changes the result of SELECT * invalidates the plan.
	if _, err := db.Exec(`ALTER TABLE stmt_cache_probe ADD COLUMN extra INT`); err != nil {
		t.Fatal(err)
	}
	var withExtra []struct {
		ID    int    `db:"id"`
		Name  string `db:"name"`
		Extra *int   `db:"extra"`
	}
	if err := db.Select(&withExtra, query, 0); err != nil || len(withExtra) != 1 {
		t.Fatalf("select after schema change: %v %v", withExtra, err)
	}
	var count int
	if err := db.Get(&count, `SELECT COUNT(*) FROM stmt_cache_probe WHERE name = $1`, "a"); err != nil || count != 1 {
		t.Fatalf("get: %d %v", count, err)
	}
	if err := db.Get(&count, `SELECT COUNT(*) FROM missing_table`); err == nil {
		t.Fatal("expected error for a missing table")
	}
	_, _ = db.Exec(`DROP TABLE stmt_cache_probe`)
}
