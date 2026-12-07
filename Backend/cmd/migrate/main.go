// migrate applies the SQL files in Migrations/ to the database in DB_* (the
// owner account, not an RLS account). It replaces `make migrate-up`: goose
// cannot parse the YYYY-MM-DD-NN_name.sql file names.
//
//	migrate status                 list applied and pending migrations
//	migrate up                     apply every pending migration
//	migrate [-dir ../Migrations] [-allow-out-of-order] up
//
// Each migration runs in its own transaction together with its row in
// goose_db_version, so a failure leaves the database at the last good version.
// An advisory lock stops two deploys from migrating at once. Back up the
// database first (pg_dump) and stop the API and worker if a migration notes
// that it rewrites large tables.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/migrate"
)

// lockKey is an arbitrary constant shared by every migrate run.
const lockKey = 7_331_204_517

func main() {
	dir := flag.String("dir", "../Migrations", "folder berisi file migrasi")
	allowOutOfOrder := flag.Bool("allow-out-of-order", false, "jalankan migrasi lama yang terlewat walau versi yang lebih baru sudah ada")
	timeout := flag.Duration("timeout", 30*time.Minute, "batas waktu seluruh proses")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Pemakaian: migrate [-dir folder] [-allow-out-of-order] status|up")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 || (flag.Arg(0) != "status" && flag.Arg(0) != "up") {
		flag.Usage()
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	err := run(ctx, flag.Arg(0), *dir, *allowOutOfOrder)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Gagal:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, command, dir string, allowOutOfOrder bool) error {
	files, err := migrate.Load(dir)
	if err != nil {
		return err
	}
	cfg := config.Load()
	db, err := database.New(cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		return err
	}
	defer db.Close()
	conn, err := db.DB.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err = conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, lockKey); err != nil {
		return fmt.Errorf("ambil kunci migrasi: %w", err)
	}
	defer conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, lockKey) //nolint:errcheck

	var tracked bool
	if err = conn.QueryRowContext(ctx, `SELECT to_regclass('goose_db_version') IS NOT NULL`).Scan(&tracked); err != nil {
		return err
	}
	applied := map[int64]bool{}
	if tracked {
		if applied, err = appliedVersions(ctx, conn); err != nil {
			return err
		}
	}
	pending, err := migrate.Pending(files, applied, allowOutOfOrder)
	if err != nil {
		return err
	}
	fmt.Printf("Database %s di %s: %d migrasi tercatat, %d belum dijalankan (dari %d file).\n",
		cfg.DBName, cfg.DBHost, countApplied(files, applied), len(pending), len(files))
	if command == "status" {
		for _, file := range pending {
			fmt.Println("  belum:", file.Name)
		}
		return nil
	}
	if !tracked {
		return bootstrap(ctx, conn, pending)
	}
	for _, file := range pending {
		started := time.Now()
		if err = apply(ctx, conn, file); err != nil {
			return fmt.Errorf("%s: %w (database tetap di versi sebelumnya)", file.Name, err)
		}
		fmt.Printf("  OK   %s (%s)\n", file.Name, time.Since(started).Round(time.Millisecond))
	}
	if len(pending) == 0 {
		fmt.Println("Tidak ada migrasi baru.")
	} else {
		fmt.Println("Selesai.")
	}
	return nil
}

// bootstrap builds a new database (no goose_db_version yet) in one
// transaction: every migration, then the version table, as
// Backend/scripts/reset-database.ps1 does. Creating the table last keeps it
// out of the GRANT ... ON ALL SEQUENCES statements in migrations 51-54, and a
// failure leaves the database empty instead of half built.
func bootstrap(ctx context.Context, conn *sql.Conn, files []migrate.File) error {
	started := time.Now()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for _, file := range files {
		if err = execUp(ctx, tx, file); err != nil {
			return fmt.Errorf("%s: %w (tidak ada yang disimpan)", file.Name, err)
		}
		fmt.Println("  OK  ", file.Name)
	}
	if _, err = tx.ExecContext(ctx, `CREATE TABLE goose_db_version (id serial PRIMARY KEY, version_id bigint NOT NULL, is_applied boolean NOT NULL, tstamp timestamp DEFAULT now())`); err != nil {
		return fmt.Errorf("buat goose_db_version: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO goose_db_version (version_id, is_applied) VALUES (0, true)`); err != nil {
		return err
	}
	for _, file := range files {
		if _, err = tx.ExecContext(ctx, `INSERT INTO goose_db_version (version_id, is_applied) VALUES ($1, true)`, file.Version); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	fmt.Printf("Database baru selesai dibangun: %d migrasi (%s).\n", len(files), time.Since(started).Round(time.Millisecond))
	return nil
}

// appliedVersions reads goose_db_version.
func appliedVersions(ctx context.Context, conn *sql.Conn) (map[int64]bool, error) {
	// goose keeps every up and down as a row; the latest row per version wins.
	rows, err := conn.QueryContext(ctx, `SELECT DISTINCT ON (version_id) version_id, is_applied FROM goose_db_version ORDER BY version_id, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	applied := map[int64]bool{}
	for rows.Next() {
		var version int64
		var ok bool
		if err = rows.Scan(&version, &ok); err != nil {
			return nil, err
		}
		if ok {
			applied[version] = true
		}
	}
	return applied, rows.Err()
}

func countApplied(files []migrate.File, applied map[int64]bool) int {
	n := 0
	for _, file := range files {
		if applied[file.Version] {
			n++
		}
	}
	return n
}

// apply runs one migration and records it, in one transaction.
func apply(ctx context.Context, conn *sql.Conn, file migrate.File) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err = execUp(ctx, tx, file); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO goose_db_version (version_id, is_applied) VALUES ($1, true)`, file.Version); err != nil {
		return err
	}
	return tx.Commit()
}

func execUp(ctx context.Context, tx *sql.Tx, file migrate.File) error {
	raw, err := os.ReadFile(file.Path)
	if err != nil {
		return err
	}
	up, err := migrate.UpSQL(string(raw))
	if err != nil {
		return err
	}
	// No arguments: pq sends a multi-statement string only through the simple
	// query protocol.
	_, err = tx.ExecContext(ctx, up)
	return err
}
