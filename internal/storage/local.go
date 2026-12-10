package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const maxLocalUploadBytes = 5 * 1024 * 1024 // 5 MiB

// LocalClient stores uploaded objects on the local filesystem and issues
// HMAC-signed upload URLs served by the Go HTTP server.
type LocalClient struct {
	baseDir       string
	uploadBaseURL string
	signingSecret []byte
	signedTTL     time.Duration
}

// NewLocalClient creates a filesystem-backed StorageClient.
func NewLocalClient(baseDir, uploadBaseURL string, signingSecret []byte) *LocalClient {
	if baseDir == "" {
		baseDir = "./uploads"
	}
	return &LocalClient{
		baseDir:       filepath.Clean(baseDir),
		uploadBaseURL: strings.TrimRight(uploadBaseURL, "/"),
		signingSecret: signingSecret,
		signedTTL:     1 * time.Hour,
	}
}

func (c *LocalClient) BaseDir() string {
	return c.baseDir
}

func (c *LocalClient) resolvePath(bucket, objectKey string) (string, error) {
	if bucket == "" || objectKey == "" {
		return "", errors.New("bucket and objectKey are required")
	}
	if strings.Contains(bucket, "/") || strings.Contains(bucket, "\\") || bucket == "." || bucket == ".." {
		return "", fmt.Errorf("invalid bucket name: %q", bucket)
	}
	cleanKey := filepath.Clean(filepath.FromSlash(strings.TrimLeft(objectKey, "/")))
	if cleanKey == "." || cleanKey == ".." || strings.HasPrefix(cleanKey, ".."+string(filepath.Separator)) || filepath.IsAbs(cleanKey) {
		return "", fmt.Errorf("invalid object key: %q", objectKey)
	}

	root := filepath.Join(c.baseDir, bucket)
	target := filepath.Join(root, cleanKey)
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("object key escapes bucket root: %q", objectKey)
	}
	return target, nil
}

func (c *LocalClient) sign(bucket, objectKey string, expires int64) string {
	mac := hmac.New(sha256.New, c.signingSecret)
	_, _ = fmt.Fprintf(mac, "%s:%s:%d", bucket, objectKey, expires)
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *LocalClient) verifySignature(bucket, objectKey string, expires int64, sig string) bool {
	if len(c.signingSecret) == 0 || sig == "" {
		return false
	}
	if time.Now().Unix() > expires {
		return false
	}
	expected := c.sign(bucket, objectKey, expires)
	return hmac.Equal([]byte(expected), []byte(sig))
}

// CreateSignedUploadURL generates a time-limited HMAC-signed PUT URL targeting HandleSignedUpload.
func (c *LocalClient) CreateSignedUploadURL(ctx context.Context, bucket, objectKey string) (string, error) {
	if _, err := c.resolvePath(bucket, objectKey); err != nil {
		return "", err
	}
	expires := time.Now().Add(c.signedTTL).Unix()
	cleanKey := strings.TrimLeft(objectKey, "/")
	sig := c.sign(bucket, cleanKey, expires)
	return fmt.Sprintf("%s/%s/%s?expires=%d&sig=%s", c.uploadBaseURL, bucket, cleanKey, expires, sig), nil
}

// VerifyObject checks that the object exists on disk and matches expectedSize.
func (c *LocalClient) VerifyObject(ctx context.Context, bucket, objectKey string, expectedSize int64) error {
	target, err := c.resolvePath(bucket, objectKey)
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrObjectNotFound
		}
		return fmt.Errorf("failed to stat local object: %w", err)
	}
	if info.IsDir() {
		return ErrObjectNotFound
	}
	if info.Size() != expectedSize {
		return fmt.Errorf("%w: expected %d, got %d", ErrSizeMismatch, expectedSize, info.Size())
	}
	return nil
}

// DeleteObjects removes the specified objects from disk, ignoring missing files.
func (c *LocalClient) DeleteObjects(ctx context.Context, bucket string, objectKeys []string) error {
	for _, key := range objectKeys {
		target, err := c.resolvePath(bucket, key)
		if err != nil {
			return err
		}
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("failed to delete local object %s: %w", key, err)
		}
	}
	return nil
}

// PutObject writes raw object bytes directly into local storage (used by seeders/tests).
func (c *LocalClient) PutObject(bucket, objectKey string, data []byte) error {
	target, err := c.resolvePath(bucket, objectKey)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("failed to create object directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".upload-*")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("failed to chmod temp file: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("failed to move uploaded object into place: %w", err)
	}
	cleanup = false
	return nil
}

// HandleSignedUpload handles PUT /storage/upload/{bucket}/{key...}?expires=...&sig=...
func (c *LocalClient) HandleSignedUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	const prefix = "/storage/upload/"
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		http.Error(w, "invalid upload path", http.StatusBadRequest)
		return
	}
	bucket, objectKey := parts[0], parts[1]

	expStr := r.URL.Query().Get("expires")
	sig := r.URL.Query().Get("sig")
	expires, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || !c.verifySignature(bucket, objectKey, expires, sig) {
		http.Error(w, "invalid or expired upload signature", http.StatusForbidden)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxLocalUploadBytes)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			http.Error(w, "upload exceeds maximum allowed size (5 MB)", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "failed to read upload body", http.StatusBadRequest)
		return
	}

	if err := c.PutObject(bucket, objectKey, data); err != nil {
		slog.Error("failed to store uploaded object", "bucket", bucket, "key", objectKey, "error", err)
		http.Error(w, "failed to store uploaded object", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"Key": fmt.Sprintf("%s/%s", bucket, objectKey),
	})
}

// HandlePublicRead handles GET/HEAD /uploads/{bucket}/{key...}
func (c *LocalClient) HandlePublicRead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	const prefix = "/uploads/"
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		http.NotFound(w, r)
		return
	}
	bucket, objectKey := parts[0], parts[1]

	target, err := c.resolvePath(bucket, objectKey)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	info, err := os.Stat(target)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}

	if ct := mime.TypeByExtension(filepath.Ext(target)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeFile(w, r, target)
}
