package storage

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestValidKeyRejectsTraversal(t *testing.T) {
	for _, key := range []string{"logos/abc/def.png", "logos/0f/1a2b.png"} {
		if !ValidKey(key) {
			t.Errorf("valid key rejected: %s", key)
		}
	}
	for _, key := range []string{"", "../x.png", "logos/../../x", "/abs.png", "logos//x.png", "Logos/X.png", `logos\x.png`} {
		if ValidKey(key) {
			t.Errorf("unsafe key accepted: %s", key)
		}
	}
}

func TestLocalStorePutIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	store, err := New(Config{Backend: "local", LocalDir: dir, PublicURL: "http://localhost:8080/public-assets/"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := store.Put(context.Background(), "logos/b1/abc.png", "image/png", []byte("png")); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "logos", "b1", "abc.png"))
	if err != nil || string(data) != "png" {
		t.Fatal("stored bytes", err)
	}
	if got := store.PublicURL("logos/b1/abc.png"); got != "http://localhost:8080/public-assets/logos/b1/abc.png" {
		t.Fatalf("url %s", got)
	}
	if err := store.Put(context.Background(), "../escape.png", "image/png", nil); err == nil {
		t.Fatal("traversal key accepted")
	}
}

func TestNewValidatesConfig(t *testing.T) {
	if _, err := New(Config{Backend: "local"}); err == nil {
		t.Fatal("missing public URL accepted")
	}
	if _, err := New(Config{Backend: "s3", PublicURL: "https://cdn.example"}); err == nil {
		t.Fatal("incomplete S3 config accepted")
	}
	if _, err := New(Config{Backend: "ftp", PublicURL: "https://cdn.example"}); err == nil {
		t.Fatal("unknown backend accepted")
	}
	if _, err := New(Config{Backend: "s3", PublicURL: "https://cdn.example", Endpoint: "s3.example.com", Bucket: "b", AccessKey: "a", SecretKey: "s"}); err != nil {
		t.Fatal(err)
	}
}
