package outbound

import (
	"context"
	"io"
)

// StoredFile describes a file that the storage adapter accepted.
type StoredFile struct {
	Key       string
	SizeBytes int64
	Checksum  string
}

// FileStorage keeps original source bytes outside PostgreSQL. Adapters may use
// a local directory in development or S3-compatible storage in production.
type FileStorage interface {
	Put(ctx context.Context, key string, content io.Reader, contentType string) (StoredFile, error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}
