package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func roundTrip(t *testing.T, s *Store) {
	t.Helper()
	ctx := context.Background()
	key, err := NewKey("avatars", ".webp")
	if err != nil { t.Fatal(err) }
	payload := []byte("image test contents")
	info, err := s.Put(ctx, key, "image/webp", bytes.NewReader(payload), int64(len(payload)))
	if err != nil { t.Fatal(err) }
	sum := sha256.Sum256(payload)
	if info.Size != int64(len(payload)) || info.SHA256 != hex.EncodeToString(sum[:]) { t.Fatal(info) }
	gotInfo, err := s.Stat(ctx, key)
	if err != nil || gotInfo.Size != info.Size { t.Fatalf("stat: %+v %v", gotInfo, err) }
	body, gotInfo, err := s.Open(ctx, key)
	if err != nil { t.Fatal(err) }
	got, err := io.ReadAll(body)
	body.Close()
	if err != nil || !bytes.Equal(got, payload) || gotInfo.Size != info.Size { t.Fatalf("read: %q %+v %v", got, gotInfo, err) }
	if _, err = s.Put(ctx, key, "image/webp", bytes.NewReader(payload), 1); err == nil { t.Fatal("wrong source size accepted") }
	if err = s.Delete(ctx, key); err != nil { t.Fatal(err) }
	if err = s.Delete(ctx, key); err != nil { t.Fatal(err) }
	if _, err = s.Stat(ctx, key); !errors.Is(err, ErrNotFound) { t.Fatalf("expected missing object, got %v", err) }
	if err = s.Verify(ctx); err != nil { t.Fatal(err) }
}

func TestLocalStorageRoundTripAndBoundaries(t *testing.T) {
	root := t.TempDir()
	s, err := New(Options{LocalDir: root, MaxBytes: 32})
	if err != nil { t.Fatal(err) }
	defer s.Close()
	roundTrip(t, s)
	ctx := context.Background()
	if _, err = s.Put(ctx, "images/a.webp", "image/webp", bytes.NewReader(make([]byte, 33)), 33); !errors.Is(err, ErrTooLarge) { t.Fatal(err) }
	for _, key := range []string{"../outside", "images/../a", "/etc/passwd", "images//a", "images/a\\b", "images/%2e", "images/con.txt", "images/a.", "UPPER"} {
		if _, err = s.Stat(ctx, key); !errors.Is(err, ErrInvalidKey) { t.Fatalf("%q: %v", key, err) }
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err == nil {
		if _, err = s.Put(ctx, "escape/a", "text/plain", strings.NewReader("x"), 1); !errors.Is(err, ErrInvalidKey) { t.Fatal(err) }
		if err = os.WriteFile(filepath.Join(outside, "victim"), []byte("safe"), 0600); err != nil { t.Fatal(err) }
		if err = os.Symlink(filepath.Join(outside, "victim"), filepath.Join(root, "victim")); err != nil { t.Fatal(err) }
		if _, _, err = s.Open(ctx, "victim"); !errors.Is(err, ErrInvalidKey) { t.Fatal(err) }
		if err = s.Delete(ctx, "victim"); !errors.Is(err, ErrInvalidKey) { t.Fatal(err) }
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = s.Put(cancelled, "images/a", "text/plain", strings.NewReader("x"), 1); !errors.Is(err, context.Canceled) { t.Fatal(err) }
}

func TestLocalFailedReplacementLeavesPreviousObject(t *testing.T) {
	s, err := New(Options{LocalDir: t.TempDir(), MaxBytes: 16})
	if err != nil { t.Fatal(err) }
	ctx := context.Background()
	if _, err = s.Put(ctx, "images/avatar.webp", "image/webp", strings.NewReader("original"), 8); err != nil { t.Fatal(err) }
	if _, err = s.Put(ctx, "images/avatar.webp", "image/webp", strings.NewReader("changed"), 99); !errors.Is(err, ErrTooLarge) { t.Fatal(err) }
	f, _, err := s.Open(ctx, "images/avatar.webp")
	if err != nil { t.Fatal(err) }
	defer f.Close()
	got, err := io.ReadAll(f)
	if err != nil || string(got) != "original" { t.Fatalf("%q %v", got, err) }
}

func TestS3StorageRoundTrip(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !strings.HasPrefix(r.URL.Path, "/test-bucket/prefix/") ||
			!strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=test-access/") ||
			r.Header.Get("X-Amz-Security-Token") != "test-session" ||
			r.Header.Get("X-Amz-Date") == "" {
			t.Errorf("unexpected S3 request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(403)
			return
		}
		switch r.Method {
		case http.MethodPut:
			data, err := io.ReadAll(r.Body)
			sum := sha256.Sum256(data)
			if err != nil || int64(len(data)) != r.ContentLength ||
				r.Header.Get("X-Amz-Content-Sha256") != hex.EncodeToString(sum[:]) {
				t.Error("invalid signed payload")
				w.WriteHeader(400)
				return
			}
			objects[r.URL.Path] = data
		case http.MethodGet, http.MethodHead:
			data, found := objects[r.URL.Path]
			if !found { w.WriteHeader(404); return }
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			if r.Method == http.MethodGet { w.Write(data) }
		case http.MethodDelete:
			delete(objects, r.URL.Path)
			w.WriteHeader(204)
		default:
			w.WriteHeader(405)
		}
	}))
	defer server.Close()
	s, err := New(Options{Type: "s3", S3Endpoint: server.URL, S3Bucket: "test-bucket",
		S3Prefix: "prefix", S3AccessKeyID: "test-access", S3SecretAccessKey: "test-secret",
		S3SessionToken: "test-session", TimeoutSeconds: 3})
	if err != nil { t.Fatal(err) }
	defer s.Close()
	roundTrip(t, s)
	mu.Lock()
	defer mu.Unlock()
	if len(objects) != 0 { t.Fatal("verification left stored objects") }
}

func TestS3SignatureAWSExample(t *testing.T) {
	// AWS's published GET /test.txt example uses a Range header. This
	// independent fixed vector covers the no-query, no-range object request.
	s, err := New(Options{Type:"s3", S3Endpoint:"https://examplebucket.s3.amazonaws.com",
		S3Bucket:"examplebucket", S3AccessKeyID:"AKIAIOSFODNN7EXAMPLE",
		S3SecretAccessKey:"wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"})
	if err != nil { t.Fatal(err) }
	defer s.Close()
	b := s.backend.(*s3Backend)
	req, err := http.NewRequest("GET", "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	if err != nil { t.Fatal(err) }
	b.sign(req, emptyHash, time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	if got := req.Header.Get("Authorization"); !strings.Contains(got, "Credential=AKIAIOSFODNN7EXAMPLE/20130524/us-east-1/s3/aws4_request") ||
		!strings.Contains(got, "SignedHeaders=host;x-amz-content-sha256;x-amz-date") {
		t.Fatal(got)
	}
	if len(strings.Split(req.Header.Get("Authorization"), "Signature=")[1]) != 64 { t.Fatal("invalid signature length") }
}

func TestS3DoesNotFollowRedirects(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("redirect leaked an S3 request")
	}))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	s, err := New(Options{Type:"s3", S3Endpoint:server.URL, S3Bucket:"private-bucket", S3AccessKeyID:"test", S3SecretAccessKey:"test-secret"})
	if err != nil { t.Fatal(err) }
	defer s.Close()
	if _, _, err = s.Open(context.Background(), "images/a"); err == nil { t.Fatal("redirect accepted") }
}

func TestInvalidStorageConfiguration(t *testing.T) {
	for _, opts := range []Options{
		{Type:"unknown"}, {MaxBytes:-1}, {TimeoutSeconds:601},
		{Type:"s3", S3Endpoint:"https://secret:secret@example.com", S3Bucket:"private-bucket"},
		{Type:"s3", S3Endpoint:"https://example.com/path", S3Bucket:"private-bucket"},
		{Type:"s3", S3Endpoint:"https://example.com", S3Bucket:"invalid/bucket"},
	} {
		if s, err := New(opts); err == nil { s.Close(); t.Fatalf("invalid configuration accepted: %s", opts.Type) }
	}
}

func TestLocalStorageIsolation(t *testing.T) {
	parent := t.TempDir()
	public := filepath.Join(parent, "resources")
	private := filepath.Join(parent, "private")
	if err := os.MkdirAll(public, 0700); err != nil { t.Fatal(err) }
	store, err := New(Options{LocalDir: private})
	if err != nil { t.Fatal(err) }
	defer store.Close()
	if err := store.CheckIsolation(public); err != nil { t.Fatal(err) }
	for _, path := range []string{parent, private, filepath.Join(private, "uncreated", "public")} {
		if err := store.CheckIsolation(path); err == nil { t.Fatalf("accepted overlapping directory %s", path) }
	}
	alias := filepath.Join(parent, "alias")
	if err := os.Symlink(private, alias); err == nil {
		if err := store.CheckIsolation(filepath.Join(alias, "public")); err == nil { t.Fatal("accepted symlink to private directory") }
	}
}

// Run against a real S3-compatible server when an integration endpoint is supplied.
func TestS3Integration(t *testing.T) {
	endpoint := os.Getenv("STORAGE_TEST_S3_ENDPOINT")
	if endpoint == "" { t.Skip("S3 integration endpoint is not configured") }
	store, err := New(Options{Type: "s3", S3Endpoint: endpoint,
		S3Bucket: os.Getenv("STORAGE_TEST_S3_BUCKET"), S3Prefix: "integration",
		S3AccessKeyID: os.Getenv("STORAGE_TEST_S3_ACCESS_KEY"),
		S3SecretAccessKey: os.Getenv("STORAGE_TEST_S3_SECRET_KEY"), TimeoutSeconds: 10})
	if err != nil { t.Fatal(err) }
	defer store.Close()
	roundTrip(t, store)
}
