package filestore_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seplatform/backend/internal/adapters/outbound/filestore"
)

func TestLocalPutOpenAndDelete(t *testing.T) {
	dir := t.TempDir()
	store, err := filestore.NewLocal(dir)
	if err != nil {
		t.Fatalf("new local: %v", err)
	}
	ctx := context.Background()

	content := "reference bytes"
	stored, err := store.Put(ctx, "sources/nested/ref.txt", strings.NewReader(content), "text/plain")
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	sum := sha256.Sum256([]byte(content))
	if stored.Key != "sources/nested/ref.txt" || stored.SizeBytes != int64(len(content)) {
		t.Fatalf("stored = %+v", stored)
	}
	if stored.Checksum != hex.EncodeToString(sum[:]) {
		t.Fatalf("checksum = %s", stored.Checksum)
	}

	reader, err := store.Open(ctx, "sources/nested/ref.txt")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	got, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if string(got) != content {
		t.Fatalf("content = %q", got)
	}
	// The file really is below the base directory, not somewhere else.
	if _, err := os.Stat(filepath.Join(dir, "sources/nested/ref.txt")); err != nil {
		t.Fatalf("stat stored file: %v", err)
	}

	if err := store.Delete(ctx, "sources/nested/ref.txt"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := store.Open(ctx, "sources/nested/ref.txt"); err == nil {
		t.Fatal("expected open after delete to fail")
	}
	if err := store.Delete(ctx, "sources/nested/ref.txt"); err != nil {
		t.Fatalf("delete missing should be a no-op: %v", err)
	}
}

func TestLocalRejectsUnsafeKeys(t *testing.T) {
	store, err := filestore.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("new local: %v", err)
	}
	ctx := context.Background()
	for _, key := range []string{"", "../escape.txt", "a/../../escape.txt", "/absolute.txt"} {
		if _, err := store.Put(ctx, key, strings.NewReader("x"), "text/plain"); err == nil {
			t.Fatalf("put accepted unsafe key %q", key)
		}
		if _, err := store.Open(ctx, key); err == nil {
			t.Fatalf("open accepted unsafe key %q", key)
		}
		if err := store.Delete(ctx, key); err == nil {
			t.Fatalf("delete accepted unsafe key %q", key)
		}
	}
}

func TestNewLocalRequiresDirectory(t *testing.T) {
	if _, err := filestore.NewLocal("  "); err == nil {
		t.Fatal("expected empty base directory error")
	}
}
