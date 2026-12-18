package fs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

func TestJSList(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "a"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b"), []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := NewStorager(pairs.WithWorkDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	it, err := s.List("")
	if err != nil {
		t.Fatal(err)
	}
	a, err := it.Next()
	if err != nil || a.Path != "a" || !a.Mode.IsDir() {
		t.Fatalf("dir: %v %v", a, err)
	}
	b, err := it.Next()
	if err != nil || b.Path != "b" || !b.Mode.IsRead() {
		t.Fatalf("file: %v %v", b, err)
	}
	if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatalf("end: %v", err)
	}
}
