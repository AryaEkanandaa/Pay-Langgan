// Package storage keeps public assets (business logos) in an S3-compatible
// bucket (AWS S3, Cloudflare R2, MinIO) or, for local development, on disk
// served by the API under /public-assets/.
package storage

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"pay-langgan/internal/config"
)

// Store saves immutable public objects. Keys are content-addressed, so an
// object is never overwritten with different bytes.
type Store interface {
	Put(ctx context.Context, key, contentType string, data []byte) error
	PublicURL(key string) string
}

// Config selects and configures a Store.
type Config struct {
	Backend   string // "s3" or "local"
	PublicURL string // base URL objects are served from, without trailing slash
	LocalDir  string
	Endpoint  string // host[:port] of the S3 API
	Region    string
	Bucket    string
	AccessKey string
	SecretKey string
	Insecure  bool // plain HTTP to the S3 endpoint (local MinIO only)
}

var keyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9/_.-]{0,200}$`)

// ValidKey rejects keys that could escape the bucket or the local directory.
func ValidKey(key string) bool {
	return keyPattern.MatchString(key) && !strings.Contains(key, "..") && !strings.Contains(key, "//")
}

// New builds the configured store.
func New(cfg Config) (Store, error) {
	base := strings.TrimRight(cfg.PublicURL, "/")
	if base == "" {
		return nil, fmt.Errorf("PUBLIC_ASSET_URL is required for asset storage")
	}
	if u, err := url.Parse(base); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, fmt.Errorf("PUBLIC_ASSET_URL must be an absolute http(s) URL without query")
	}
	switch cfg.Backend {
	case "s3":
		if cfg.Endpoint == "" || cfg.Bucket == "" || cfg.AccessKey == "" || cfg.SecretKey == "" {
			return nil, fmt.Errorf("S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY are required")
		}
		client, err := minio.New(cfg.Endpoint, &minio.Options{
			Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
			Secure: !cfg.Insecure,
			Region: cfg.Region,
		})
		if err != nil {
			return nil, fmt.Errorf("create S3 client: %w", err)
		}
		return &s3Store{client: client, bucket: cfg.Bucket, base: base}, nil
	case "local", "":
		dir := cfg.LocalDir
		if dir == "" {
			dir = "./storage/assets"
		}
		return &LocalStore{Dir: dir, Base: base}, nil
	default:
		return nil, fmt.Errorf("ASSET_STORAGE must be s3 or local")
	}
}

type s3Store struct {
	client *minio.Client
	bucket string
	base   string
}

func (s *s3Store) Put(ctx context.Context, key, contentType string, data []byte) error {
	if !ValidKey(key) {
		return fmt.Errorf("invalid asset key")
	}
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{
		ContentType:  contentType,
		CacheControl: "public, max-age=31536000, immutable",
	})
	if err != nil {
		return fmt.Errorf("upload asset: %w", err)
	}
	return nil
}

func (s *s3Store) PublicURL(key string) string { return s.base + "/" + key }

// LocalStore writes assets to disk for development. The API serves them via
// /public-assets/ (see handlers.PublicAsset).
type LocalStore struct {
	Dir  string
	Base string
}

func (s *LocalStore) Put(_ context.Context, key, _ string, data []byte) error {
	if !ValidKey(key) {
		return fmt.Errorf("invalid asset key")
	}
	target := filepath.Join(s.Dir, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	if existing, err := os.ReadFile(target); err == nil && bytes.Equal(existing, data) {
		return nil
	}
	file, err := os.CreateTemp(filepath.Dir(target), ".asset-*")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(temporary, target); err != nil {
		// Windows refuses to replace a file another request just published.
		if existing, readErr := os.ReadFile(target); readErr == nil && bytes.Equal(existing, data) {
			return nil
		}
		return err
	}
	return nil
}

func (s *LocalStore) PublicURL(key string) string { return strings.TrimRight(s.Base, "/") + "/" + key }

// Open returns the path of a stored key for serving, or an error when the key
// is invalid or missing.
func (s *LocalStore) Open(key string) (*os.File, error) {
	if !ValidKey(key) {
		return nil, os.ErrNotExist
	}
	return os.Open(filepath.Join(s.Dir, filepath.FromSlash(key)))
}

// FromConfig maps the application configuration to a store configuration.
func FromConfig(c *config.Config) Config {
	return Config{Backend: c.AssetStorage, PublicURL: c.PublicAssetURL, LocalDir: c.AssetLocalDir,
		Endpoint: c.S3Endpoint, Region: c.S3Region, Bucket: c.S3Bucket,
		AccessKey: c.S3AccessKeyID, SecretKey: c.S3SecretAccessKey, Insecure: c.S3Insecure}
}
