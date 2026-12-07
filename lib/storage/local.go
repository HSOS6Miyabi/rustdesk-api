package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type localBackend struct { root string }

func newLocal(root string) (*localBackend, error) {
	absolute, err := filepath.Abs(root)
	if err != nil { return nil, err }
	if err = os.MkdirAll(absolute, 0700); err != nil { return nil, err }
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil { return nil, err }
	info, err := os.Stat(absolute)
	if err != nil { return nil, err }
	if !info.IsDir() { return nil, errors.New("storage root is not a directory") }
	return &localBackend{root: absolute}, nil
}

// Resolve one path component at a time. Only directories created for storage
// and regular files are allowed below the configured root.
func (b *localBackend) path(key string, create bool) (string, error) {
	if err := ValidateKey(key); err != nil { return "", err }
	parts := strings.Split(key, "/")
	current := b.root
	for _, part := range parts[:len(parts)-1] {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) && create {
			if err = os.Mkdir(current, 0700); err != nil && !os.IsExist(err) { return "", err }
			info, err = os.Lstat(current)
		}
		if os.IsNotExist(err) { return "", ErrNotFound }
		if err != nil { return "", err }
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 { return "", ErrInvalidKey }
	}
	dst := filepath.Join(current, parts[len(parts)-1])
	info, err := os.Lstat(dst)
	if os.IsNotExist(err) {
		if create { return dst, nil }
		return "", ErrNotFound
	}
	if err != nil { return "", err }
	if !info.Mode().IsRegular() { return "", ErrInvalidKey }
	return dst, nil
}

func (b *localBackend) put(ctx context.Context, key, mediaType string, source io.Reader, info Info) error {
	dst, err := b.path(key, true)
	if err != nil { return err }
	temp, err := os.CreateTemp(filepath.Dir(dst), ".upload-*")
	if err != nil { return err }
	defer os.Remove(temp.Name())
	defer temp.Close()
	digest := sha256.New()
	n, err := io.Copy(io.MultiWriter(temp, digest), contextReader{ctx, source})
	if err != nil { return err }
	if n != info.Size || hex.EncodeToString(digest.Sum(nil)) != info.SHA256 {
		return errors.New("file source changed while writing")
	}
	if err = temp.Sync(); err != nil { return err }
	if err = temp.Close(); err != nil { return err }
	if err = ctx.Err(); err != nil { return err }
	return os.Rename(temp.Name(), dst)
}

func (b *localBackend) open(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	dst, err := b.path(key, false)
	if err != nil { return nil, Info{}, err }
	f, err := os.Open(dst)
	if os.IsNotExist(err) { return nil, Info{}, ErrNotFound }
	if err != nil { return nil, Info{}, err }
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		if err == nil { err = ErrInvalidKey }
		return nil, Info{}, err
	}
	return f, Info{Size: info.Size()}, nil
}

func (b *localBackend) stat(ctx context.Context, key string) (Info, error) {
	f, info, err := b.open(ctx, key)
	if err == nil { err = f.Close() }
	return info, err
}
func (b *localBackend) remove(ctx context.Context, key string) error {
	dst, err := b.path(key, false)
	if errors.Is(err, ErrNotFound) { return nil }
	if err != nil { return err }
	err = os.Remove(dst)
	if os.IsNotExist(err) { return nil }
	return err
}
func (b *localBackend) close() {}
