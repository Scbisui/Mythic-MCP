package filestore

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func newTestStore(t *testing.T, mutate func(*Config)) *FileStore {
	t.Helper()
	cfg := &Config{
		Enabled:         true,
		StoragePath:     t.TempDir(),
		TokenExpiry:     time.Minute,
		MaxFileSizeMB:   10,
		CleanupInterval: time.Hour,
		BaseURL:         "http://localhost:3333",
	}
	if mutate != nil {
		mutate(cfg)
	}
	fs, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	t.Cleanup(fs.Close)
	return fs
}

func serveRequest(fs *FileStore, downloadURL, token string) *httptest.ResponseRecorder {
	u, err := url.Parse(downloadURL)
	if err != nil {
		return nil
	}
	q := u.Query()
	if token == "" {
		token = q.Get("token")
		q.Set("token", token)
	} else {
		q.Set("token", token)
	}
	u.RawQuery = q.Encode()

	req := httptest.NewRequest(http.MethodGet, u.RequestURI(), nil)
	rec := httptest.NewRecorder()
	fs.ServeDownload(rec, req)
	return rec
}

func TestNewGeneratesDistinctRandomSecrets(t *testing.T) {
	cfg1 := &Config{
		Enabled:         true,
		StoragePath:     t.TempDir(),
		TokenExpiry:     time.Minute,
		MaxFileSizeMB:   10,
		CleanupInterval: time.Hour,
	}
	cfg2 := &Config{
		Enabled:         true,
		StoragePath:     t.TempDir(),
		TokenExpiry:     time.Minute,
		MaxFileSizeMB:   10,
		CleanupInterval: time.Hour,
	}

	fs1, err := New(cfg1)
	if err != nil {
		t.Fatalf("New(cfg1) error: %v", err)
	}
	defer fs1.Close()
	fs2, err := New(cfg2)
	if err != nil {
		t.Fatalf("New(cfg2) error: %v", err)
	}
	defer fs2.Close()

	if len(cfg1.Secret) != 0 || len(cfg2.Secret) != 0 {
		t.Fatal("New() unexpectedly mutated caller-provided empty Secret")
	}
	if len(fs1.cfg.Secret) == 0 || len(fs2.cfg.Secret) == 0 {
		t.Fatal("New() left an empty HMAC secret")
	}
	if hmac.Equal(fs1.cfg.Secret, fs2.cfg.Secret) {
		t.Fatal("New() produced identical secrets for two independent stores")
	}

	const fileID = "synthetic-file-id"
	tok1 := fs1.generateToken(fileID)
	tok2 := fs2.generateToken(fileID)
	if tok1 == tok2 {
		t.Fatal("stores with independent secrets produced identical tokens")
	}

	emptyKeyMac := hmac.New(sha256.New, nil)
	emptyKeyMac.Write([]byte(fileID))
	emptyKeyToken := hex.EncodeToString(emptyKeyMac.Sum(nil))
	if tok1 == emptyKeyToken || tok2 == emptyKeyToken {
		t.Fatal("token matches HMAC-SHA256 signed with an empty key")
	}
}

func TestNewPreservesExplicitSecret(t *testing.T) {
	explicit := []byte("synthetic-explicit-test-secret")
	fs := newTestStore(t, func(c *Config) {
		c.Secret = explicit
	})

	const fileID = "synthetic-file-id"
	if got := fs.generateToken(fileID); got != fs.generateToken(fileID) {
		t.Fatal("token generation is not deterministic for a fixed secret")
	}

	mac := hmac.New(sha256.New, explicit)
	mac.Write([]byte(fileID))
	want := hex.EncodeToString(mac.Sum(nil))
	if got := fs.generateToken(fileID); got != want {
		t.Fatal("token does not use caller-provided explicit secret")
	}
}

func TestStoreFileAndServeDownload(t *testing.T) {
	fs := newTestStore(t, nil)
	payload := []byte("synthetic artifact payload")
	resp, err := fs.StoreFile(payload, "artifact.bin", FileTypePayload, "application/octet-stream")
	if err != nil {
		t.Fatalf("StoreFile() error: %v", err)
	}

	u, err := url.Parse(resp.DownloadURL)
	if err != nil {
		t.Fatalf("invalid download URL: %v", err)
	}
	token := u.Query().Get("token")
	if token == "" {
		t.Fatal("download URL missing token")
	}
	if resp.ExpiresInSeconds != int(time.Minute.Seconds()) {
		t.Fatalf("unexpected ExpiresInSeconds: %d", resp.ExpiresInSeconds)
	}

	// Wrong token must be rejected and must not consume the file.
	wrongRec := serveRequest(fs, resp.DownloadURL, "0000000000000000000000000000000000000000000000000000000000000000")
	if wrongRec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d, want %d", wrongRec.Code, http.StatusUnauthorized)
	}

	// Correct token serves the file once.
	rec := serveRequest(fs, resp.DownloadURL, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("ServeDownload() status = %d, want %d", rec.Code, http.StatusOK)
	}
	got, err := io.ReadAll(rec.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatal("served payload does not match stored payload")
	}
	if rec.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}

	// Token reuse must fail after the one-time serve.
	reuseRec := serveRequest(fs, resp.DownloadURL, "")
	if reuseRec.Code == http.StatusOK {
		t.Fatal("reused token unexpectedly succeeded")
	}
}

func TestServeDownloadExpiredToken(t *testing.T) {
	fs := newTestStore(t, nil)
	resp, err := fs.StoreFile([]byte("synthetic"), "expired.bin", FileTypeDownload, "application/octet-stream")
	if err != nil {
		t.Fatalf("StoreFile() error: %v", err)
	}

	fs.mu.Lock()
	fs.files[resp.FileID].ExpiresAt = time.Now().Add(-time.Second)
	fs.mu.Unlock()

	rec := serveRequest(fs, resp.DownloadURL, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired token status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestServeDownloadMethodNotAllowed(t *testing.T) {
	fs := newTestStore(t, nil)
	req := httptest.NewRequest(http.MethodPost, "/download/nonexistent", nil)
	rec := httptest.NewRecorder()
	fs.ServeDownload(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	fs := newTestStore(t, nil)
	fs.Close()
	fs.Close()
}
