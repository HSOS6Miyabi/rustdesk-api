// Package storage manages private, application-owned files independently of the
// persistence technology used by the service. HTTP access is a business-layer concern.
package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"path/filepath"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	DefaultDirectory = "data/files"
	DefaultMaxBytes int64 = 64 << 20
	DefaultTimeoutSeconds = 60
	DefaultRegion = "us-east-1"
)

var (
	ErrNotFound = errors.New("stored file not found")
	ErrInvalidKey = errors.New("invalid storage key")
	ErrTooLarge = errors.New("file exceeds the configured storage size limit")
	keyPart = regexp.MustCompile("^[a-z0-9][a-z0-9._-]{0,127}$")
)

// Options selects the write and read location for application-owned files.
// Existing keys are independent of the configured provider.
type Options struct {
	Type string `mapstructure:"type"`
	LocalDir string `mapstructure:"local-dir"`
	MaxBytes int64 `mapstructure:"max-bytes"`
	TimeoutSeconds int `mapstructure:"timeout-seconds"`
	S3Endpoint string `mapstructure:"s3-endpoint"`
	S3Region string `mapstructure:"s3-region"`
	S3Bucket string `mapstructure:"s3-bucket"`
	S3Prefix string `mapstructure:"s3-prefix"`
	S3AccessKeyID string `mapstructure:"s3-access-key-id"`
	S3SecretAccessKey string `mapstructure:"s3-secret-access-key"`
	S3SessionToken string `mapstructure:"s3-session-token"`
}

type Info struct {
	Size int64
	SHA256 string // populated when a file is written
}

type backend interface {
	put(context.Context, string, string, io.Reader, Info) error
	open(context.Context, string) (io.ReadCloser, Info, error)
	stat(context.Context, string) (Info, error)
	remove(context.Context, string) error
	close()
}

// Store is safe for concurrent use. Each caller supplies a server-generated
// key and controls which users may access it.
type Store struct {
	backend backend
	maxBytes int64
}

func New(opts Options) (*Store, error) {
	if opts.Type == "" { opts.Type = "local" }
	if opts.LocalDir == "" { opts.LocalDir = DefaultDirectory }
	if opts.MaxBytes == 0 { opts.MaxBytes = DefaultMaxBytes }
	if opts.TimeoutSeconds == 0 { opts.TimeoutSeconds = DefaultTimeoutSeconds }
	if opts.S3Region == "" { opts.S3Region = DefaultRegion }
	if opts.MaxBytes < 1 || opts.MaxBytes > 1<<30 {
		return nil, errors.New("storage.max-bytes must be between 1 and 1073741824")
	}
	if opts.TimeoutSeconds < 1 || opts.TimeoutSeconds > 600 {
		return nil, errors.New("storage.timeout-seconds must be between 1 and 600")
	}
	var driver backend
	var err error
	switch opts.Type {
	case "local":
		driver, err = newLocal(opts.LocalDir)
	case "s3":
		driver, err = newS3(opts)
	default:
		return nil, errors.New("storage.type must be local or s3")
	}
	if err != nil { return nil, err }
	return &Store{backend: driver, maxBytes: opts.MaxBytes}, nil
}

// ValidateKey accepts only portable, relative object keys. A key is never a
// user-supplied filename or a filesystem path.
func ValidateKey(key string) error {
	if len(key) == 0 || len(key) > 512 { return ErrInvalidKey }
	for _, part := range strings.Split(key, "/") {
		if !keyPart.MatchString(part) || strings.HasSuffix(part, ".") {
			return ErrInvalidKey
		}
		// Windows treats these names as devices, even with an extension.
		stem := strings.SplitN(part, ".", 2)[0]
		switch stem {
		case "con", "prn", "aux", "nul", "com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9", "lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9":
			return ErrInvalidKey
		}
	}
	return nil
}

// NewKey creates a non-guessable key in a business-owned namespace.
func NewKey(namespace, extension string) (string, error) {
	if err := ValidateKey(namespace); err != nil { return "", err }
	var token [24]byte
	if _, err := rand.Read(token[:]); err != nil { return "", err }
	key := namespace + "/" + hex.EncodeToString(token[:])
	if extension != "" {
		if filepath.Ext("file"+extension) != extension { return "", ErrInvalidKey }
		key += extension
	}
	if err := ValidateKey(key); err != nil { return "", err }
	return key, nil
}

// CheckIsolation rejects a local storage directory overlapping any public resource
// tree, including aliases introduced through existing symbolic links.
func (s *Store) CheckIsolation(publicDirs ...string) error {
	local, ok := s.backend.(*localBackend)
	if !ok { return nil }
	for _, dir := range publicDirs {
		if dir == "" { continue }
		resolved, err := resolvePath(dir)
		if err != nil { return err }
		if pathContains(local.root, resolved) || pathContains(resolved, local.root) {
			return errors.New("local file storage must be separate from public resource directories")
		}
	}
	return nil
}

// Resolve existing ancestors as well as paths that have not been created yet.
func resolvePath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil { return "", err }
	resolved, err := filepath.EvalSymlinks(absolute)
	if err == nil { return resolved, nil }
	if !os.IsNotExist(err) { return "", err }
	parent := filepath.Dir(absolute)
	if parent == absolute { return "", err }
	resolved, err = resolvePath(parent)
	if err != nil { return "", err }
	return filepath.Join(resolved, filepath.Base(absolute)), nil
}

func pathContains(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func (s *Store) MaxBytes() int64 { return s.maxBytes }

type contextReader struct { ctx context.Context; reader io.Reader }
func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil { return 0, err }
	return r.reader.Read(p)
}

// Put stores a complete file from a seekable source without loading it into
// memory. The caller must not change the source until the operation returns.
// Local writes become visible atomically. S3 writes use a signed payload hash.
// Use a new key when publishing a replacement, and publish its reference only
// after Put succeeds.
func (s *Store) Put(ctx context.Context, key, mediaType string, source io.ReadSeeker, size int64) (Info, error) {
	if err := ValidateKey(key); err != nil { return Info{}, err }
	if err := ctx.Err(); err != nil { return Info{}, err }
	if size < 0 || size > s.maxBytes { return Info{}, ErrTooLarge }
	if source == nil { return Info{}, errors.New("missing file source") }
	typ, params, err := mime.ParseMediaType(mediaType)
	if err != nil || !strings.Contains(typ, "/") { return Info{}, errors.New("invalid file media type") }
	mediaType = mime.FormatMediaType(typ, params)
	start, err := source.Seek(0, io.SeekCurrent)
	if err != nil { return Info{}, err }
	end, err := source.Seek(0, io.SeekEnd)
	if err != nil { return Info{}, err }
	if _, err = source.Seek(start, io.SeekStart); err != nil { return Info{}, err }
	if end-start != size { return Info{}, errors.New("file size does not match the supplied source") }
	hash := sha256.New()
	if _, err = io.CopyN(hash, contextReader{ctx, source}, size); err != nil { return Info{}, err }
	if _, err = source.Seek(start, io.SeekStart); err != nil { return Info{}, err }
	info := Info{Size: size, SHA256: hex.EncodeToString(hash.Sum(nil))}
	if err = s.backend.put(ctx, key, mediaType, io.LimitReader(contextReader{ctx, source}, size), info); err != nil {
		return Info{}, err
	}
	return info, nil
}

func (s *Store) Open(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	if err := ValidateKey(key); err != nil { return nil, Info{}, err }
	if err := ctx.Err(); err != nil { return nil, Info{}, err }
	return s.backend.open(ctx, key)
}
func (s *Store) Stat(ctx context.Context, key string) (Info, error) {
	if err := ValidateKey(key); err != nil { return Info{}, err }
	if err := ctx.Err(); err != nil { return Info{}, err }
	return s.backend.stat(ctx, key)
}
// Delete is idempotent, including when a file has already been removed.
func (s *Store) Delete(ctx context.Context, key string) error {
	if err := ValidateKey(key); err != nil { return err }
	if err := ctx.Err(); err != nil { return err }
	return s.backend.remove(ctx, key)
}

// Verify exercises the selected backend's actual write, read, stat and delete
// permissions using a fresh temporary object, without touching business data.
func (s *Store) Verify(ctx context.Context) (err error) {
	key, err := NewKey("health", ".bin")
	if err != nil { return err }
	payload := []byte("rustdesk-storage")
	if int64(len(payload)) > s.maxBytes { payload = payload[:int(s.maxBytes)] }
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if removeErr := s.Delete(cleanup, key); removeErr != nil {
			err = errors.Join(err, fmt.Errorf("remove storage verification file: %w", removeErr))
		}
	}()
	if _, err = s.Put(ctx, key, "application/octet-stream", bytes.NewReader(payload), int64(len(payload))); err != nil { return err }
	info, err := s.Stat(ctx, key)
	if err != nil { return err }
	if info.Size != int64(len(payload)) { return errors.New("storage returned an unexpected file size") }
	body, info, err := s.Open(ctx, key)
	if err != nil { return err }
	defer body.Close()
	got, err := io.ReadAll(io.LimitReader(body, int64(len(payload))+1))
	if err != nil { return err }
	if info.Size != int64(len(payload)) || !bytes.Equal(payload, got) {
		return errors.New("storage verification returned different file contents")
	}
	return nil
}

func (s *Store) Close() { s.backend.close() }
