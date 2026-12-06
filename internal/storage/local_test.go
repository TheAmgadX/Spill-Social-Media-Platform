package storage_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TheAmgadX/Spill-Social-Media-Platform/internal/storage"
)

func TestLocalClient_LifecycleAndSecurity(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	secret := []byte("01234567890123456789012345678901")

	mux := http.NewServeMux()
	var client *storage.LocalClient
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client = storage.NewLocalClient(tmpDir, srv.URL+"/storage/upload", secret)
	mux.HandleFunc("/storage/upload/", client.HandleSignedUpload)
	mux.HandleFunc("/uploads/", client.HandlePublicRead)

	key := "u/550e8400-e29b-41d4-a716-446655440000/avatar.png"
	payload := []byte("\x89PNG\r\n\x1a\ntest-image-bytes")

	// Before upload, VerifyObject must return ErrObjectNotFound.
	if err := client.VerifyObject(ctx, "media", key, int64(len(payload))); !errors.Is(err, storage.ErrObjectNotFound) {
		t.Fatalf("expected ErrObjectNotFound before upload, got %v", err)
	}

	// Unsigned / tampered upload must be rejected with 403.
	badReq, _ := http.NewRequest(http.MethodPut, srv.URL+"/storage/upload/media/"+key+"?expires=9999999999&sig=deadbeef", bytes.NewReader(payload))
	badResp, err := http.DefaultClient.Do(badReq)
	if err != nil {
		t.Fatalf("tampered PUT failed: %v", err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusForbidden {
		t.Errorf("expected 403 for invalid signature, got %d", badResp.StatusCode)
	}

	// Valid signed upload URL -> PUT succeeds.
	signedURL, err := client.CreateSignedUploadURL(ctx, "media", key)
	if err != nil {
		t.Fatalf("CreateSignedUploadURL failed: %v", err)
	}
	putReq, _ := http.NewRequest(http.MethodPut, signedURL, bytes.NewReader(payload))
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatalf("PUT signedURL failed: %v", err)
	}
	putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for signed PUT, got %d", putResp.StatusCode)
	}

	// VerifyObject passes for exact size and fails for mismatched size.
	if err := client.VerifyObject(ctx, "media", key, int64(len(payload))); err != nil {
		t.Fatalf("VerifyObject failed: %v", err)
	}
	if err := client.VerifyObject(ctx, "media", key, int64(len(payload)+10)); !errors.Is(err, storage.ErrSizeMismatch) {
		t.Fatalf("expected ErrSizeMismatch, got %v", err)
	}

	// Public GET serves the exact uploaded bytes.
	getResp, err := http.Get(srv.URL + "/uploads/media/" + key)
	if err != nil {
		t.Fatalf("GET public object failed: %v", err)
	}
	defer getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for GET public object, got %d", getResp.StatusCode)
	}
	var gotBuf bytes.Buffer
	_, _ = gotBuf.ReadFrom(getResp.Body)
	if !bytes.Equal(gotBuf.Bytes(), payload) {
		t.Fatalf("downloaded bytes mismatch: got %q, want %q", gotBuf.Bytes(), payload)
	}

	// Path traversal must be rejected.
	if _, err := client.CreateSignedUploadURL(ctx, "media", "../../etc/passwd"); err == nil {
		t.Error("expected path traversal object key to be rejected")
	}

	// DeleteObjects removes file from disk.
	if err := client.DeleteObjects(ctx, "media", []string{key}); err != nil {
		t.Fatalf("DeleteObjects failed: %v", err)
	}
	if err := client.VerifyObject(ctx, "media", key, int64(len(payload))); !errors.Is(err, storage.ErrObjectNotFound) {
		t.Fatalf("expected ErrObjectNotFound after delete, got %v", err)
	}

	// Oversized upload (> 5 MiB) rejected with 413.
	bigKey := "u/550e8400-e29b-41d4-a716-446655440000/huge.png"
	bigURL, err := client.CreateSignedUploadURL(ctx, "media", bigKey)
	if err != nil {
		t.Fatalf("CreateSignedUploadURL bigKey failed: %v", err)
	}
	oversized := strings.NewReader(strings.Repeat("a", (5*1024*1024)+10))
	bigReq, _ := http.NewRequest(http.MethodPut, bigURL, oversized)
	bigResp, err := http.DefaultClient.Do(bigReq)
	if err != nil {
		t.Fatalf("oversized PUT failed: %v", err)
	}
	bigResp.Body.Close()
	if bigResp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("expected 413 for >5MB upload, got %d", bigResp.StatusCode)
	}
}
