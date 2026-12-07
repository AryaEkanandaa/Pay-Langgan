package migrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("-- +goose Up\nSELECT 1;\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestLoadOrdersByVersion(t *testing.T) {
	dir := writeFiles(t, "2026-12-06-10_b.sql", "2026-03-27-02_a.sql", "2026-03-27-01_first.sql", "README.md")
	files, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := []int64{files[0].Version, files[1].Version, files[2].Version}
	if got[0] != 1 || got[1] != 2 || got[2] != 10 || len(files) != 3 {
		t.Fatalf("versions = %v (%d files)", got, len(files))
	}
}

func TestLoadRejectsBadNamesAndDuplicates(t *testing.T) {
	if _, err := Load(writeFiles(t, "2026-03-27-01_a.sql", "create_users.sql")); err == nil {
		t.Fatal("unknown name accepted")
	}
	if _, err := Load(writeFiles(t, "2026-03-27-01_a.sql", "2026-04-01-01_b.sql")); err == nil || !strings.Contains(err.Error(), "dua kali") {
		t.Fatalf("duplicate version: %v", err)
	}
	if _, err := Load(writeFiles(t)); err == nil {
		t.Fatal("empty folder accepted")
	}
}

func TestUpSQL(t *testing.T) {
	up, err := UpSQL("-- +goose Up\nCREATE TABLE a (id int);\n-- +goose Down\nDROP TABLE a;\n")
	if err != nil || !strings.Contains(up, "CREATE TABLE a") || strings.Contains(up, "DROP TABLE") {
		t.Fatalf("up = %q, err = %v", up, err)
	}
	if _, err := UpSQL("CREATE TABLE a (id int);"); err == nil {
		t.Fatal("missing Up marker accepted")
	}
	if _, err := UpSQL("-- +goose Up\n\n-- +goose Down\nDROP TABLE a;"); err == nil {
		t.Fatal("empty Up accepted")
	}
}

func TestPending(t *testing.T) {
	files := []File{{Version: 1, Name: "1"}, {Version: 2, Name: "2"}, {Version: 3, Name: "3"}}
	pending, err := Pending(files, map[int64]bool{0: true, 1: true}, false)
	if err != nil || len(pending) != 2 || pending[0].Version != 2 {
		t.Fatalf("pending = %v, err = %v", pending, err)
	}
	if _, err = Pending(files, map[int64]bool{1: true, 3: true}, false); err == nil {
		t.Fatal("skipped migration accepted")
	}
	pending, err = Pending(files, map[int64]bool{1: true, 3: true}, true)
	if err != nil || len(pending) != 1 || pending[0].Version != 2 {
		t.Fatalf("out of order pending = %v, err = %v", pending, err)
	}
}

// The real Migrations folder must always load: a bad file name would stop a
// production deploy.
func TestRepositoryMigrationsLoad(t *testing.T) {
	files, err := Load("../../../Migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file.Path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = UpSQL(string(raw)); err != nil {
			t.Errorf("%s: %v", file.Name, err)
		}
	}
}
