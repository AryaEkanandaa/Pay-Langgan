// Package migrate reads the SQL files in Migrations/ and decides which ones a
// database still needs. Files are named YYYY-MM-DD-NN_name.sql (goose cannot
// parse these names), NN is the version, and applied versions are recorded in
// goose_db_version, the table the local reset script and the .tmp runners use.
package migrate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// File is one migration file.
type File struct {
	Version int64
	Name    string
	Path    string
}

var namePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-(\d+)_[A-Za-z0-9_]+\.sql$`)

// Load lists the migrations in dir, ordered by version. Any .sql file with an
// unexpected name and any repeated version is an error, so a typo never skips
// a migration silently.
func Load(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("baca folder migrasi %s: %w", dir, err)
	}
	var files []File
	seen := map[int64]string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(name), ".sql") {
			continue
		}
		match := namePattern.FindStringSubmatch(name)
		if match == nil {
			return nil, fmt.Errorf("nama migrasi tidak dikenali: %s", name)
		}
		version, err := strconv.ParseInt(match[1], 10, 64)
		if err != nil || version <= 0 {
			return nil, fmt.Errorf("nomor migrasi tidak valid: %s", name)
		}
		if other, ok := seen[version]; ok {
			return nil, fmt.Errorf("nomor migrasi %d dipakai dua kali: %s dan %s", version, other, name)
		}
		seen[version] = name
		files = append(files, File{Version: version, Name: name, Path: filepath.Join(dir, name)})
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("tidak ada file migrasi di %s", dir)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Version < files[j].Version })
	return files, nil
}

// UpSQL returns the part of a migration between "-- +goose Up" and
// "-- +goose Down".
func UpSQL(content string) (string, error) {
	start := strings.Index(content, "-- +goose Up")
	if start < 0 {
		return "", errors.New("penanda -- +goose Up tidak ditemukan")
	}
	up := content[start:]
	if end := strings.Index(up, "-- +goose Down"); end >= 0 {
		up = up[:end]
	}
	if strings.TrimSpace(strings.TrimPrefix(up, "-- +goose Up")) == "" {
		return "", errors.New("bagian Up kosong")
	}
	return up, nil
}

// Pending returns the files not yet applied, in order. A pending file whose
// version is lower than the highest applied one means the database skipped a
// migration; that is refused unless allowOutOfOrder is set, because later
// migrations may depend on it.
func Pending(files []File, applied map[int64]bool, allowOutOfOrder bool) ([]File, error) {
	var highest int64
	for version := range applied {
		if version > highest {
			highest = version
		}
	}
	var pending, skipped []File
	for _, file := range files {
		if applied[file.Version] {
			continue
		}
		if file.Version < highest {
			skipped = append(skipped, file)
		}
		pending = append(pending, file)
	}
	if len(skipped) > 0 && !allowOutOfOrder {
		names := make([]string, len(skipped))
		for i, file := range skipped {
			names[i] = file.Name
		}
		return nil, fmt.Errorf("database sudah di versi %d tetapi migrasi lebih lama belum dijalankan: %s (pakai -allow-out-of-order bila memang disengaja)", highest, strings.Join(names, ", "))
	}
	return pending, nil
}
