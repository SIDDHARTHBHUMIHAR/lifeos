package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestLocalPutOpenDelete(t *testing.T) {
	dir := t.TempDir()
	s, err := NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	key := uuid.NewString() + "/" + uuid.NewString()

	size, sum, err := s.Put(ctx, key, strings.NewReader("hello"), 10)
	if err != nil || size != 5 || sum != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Fatalf("put: %d %s %v", size, sum, err)
	}
	info, _ := os.Stat(filepath.Join(dir, key))
	if info.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %v, want 0600", info.Mode().Perm())
	}
	f, err := s.Open(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	f.Close()
	if string(b) != "hello" {
		t.Errorf("read back %q", b)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Errorf("open after delete: %v", err)
	}
}

func TestLocalRejectsOversizeAndBadKeys(t *testing.T) {
	s, _ := NewLocal(t.TempDir())
	ctx := context.Background()
	key := uuid.NewString() + "/" + uuid.NewString()
	if _, _, err := s.Put(ctx, key, strings.NewReader("too long"), 3); !errors.Is(err, ErrTooLarge) {
		t.Errorf("oversize: %v", err)
	}
	if _, err := s.Open(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Error("an oversize upload must not leave a file behind")
	}
	for _, bad := range []string{"../etc/passwd", uuid.NewString() + "/../../x", "a/b", "/abs/" + uuid.NewString()} {
		if _, _, err := s.Put(ctx, bad, strings.NewReader("x"), 10); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("key %q accepted: %v", bad, err)
		}
	}
}
