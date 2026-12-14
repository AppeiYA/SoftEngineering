// Package filestore keeps original reference bytes on the local filesystem.
// It is the development adapter for the FileStorage port; production can use
// an S3-compatible adapter behind the same port.
package filestore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/seplatform/backend/internal/ports/outbound"
)

// Local stores files below one base directory.
type Local struct {
	baseDir string
}

var _ outbound.FileStorage = (*Local)(nil)

// NewLocal creates the base directory and returns the adapter.
func NewLocal(baseDir string) (*Local, error) {
	baseDir = strings.TrimSpace(baseDir)
	if baseDir == "" {
		return nil, fmt.Errorf("filestore: base directory must be set")
	}
	abs, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("filestore: resolve base directory: %w", err)
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, fmt.Errorf("filestore: create base directory: %w", err)
	}
	return &Local{baseDir: abs}, nil
}

// Put writes content under key and returns its checksum.
func (l *Local) Put(ctx context.Context, key string, content io.Reader, contentType string) (outbound.StoredFile, error) {
	path, err := l.path(key)
	if err != nil {
		return outbound.StoredFile{}, err
	}
	if err := ctx.Err(); err != nil {
		return outbound.StoredFile{}, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return outbound.StoredFile{}, fmt.Errorf("filestore: create key directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return outbound.StoredFile{}, fmt.Errorf("filestore: open %q: %w", key, err)
	}
	hash := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(f, hash), content)
	closeErr := f.Close()
	if copyErr != nil {
		return outbound.StoredFile{}, fmt.Errorf("filestore: write %q: %w", key, copyErr)
	}
	if closeErr != nil {
		return outbound.StoredFile{}, fmt.Errorf("filestore: close %q: %w", key, closeErr)
	}
	return outbound.StoredFile{Key: key, SizeBytes: size, Checksum: hex.EncodeToString(hash.Sum(nil))}, nil
}

// Open reads a stored file.
func (l *Local) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	path, err := l.path(key)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("filestore: open %q: %w", key, err)
	}
	return f, nil
}

// Delete removes a stored file.
func (l *Local) Delete(ctx context.Context, key string) error {
	path, err := l.path(key)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("filestore: delete %q: %w", key, err)
	}
	return nil
}

func (l *Local) path(key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", fmt.Errorf("filestore: key must be set")
	}
	if filepath.IsAbs(key) || strings.Contains(key, "..") {
		return "", fmt.Errorf("filestore: unsafe key %q", key)
	}
	clean := filepath.Clean(key)
	if clean == "." || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("filestore: unsafe key %q", key)
	}
	return filepath.Join(l.baseDir, clean), nil
}
