package fs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
)

func TestWriteOffset(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStorager(pairs.WithWorkDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("abcdef"), 0600); err != nil {
		t.Fatal(err)
	}
	n, err := s.Write("file", strings.NewReader("XY"), 2, pairs.WithOffset(2))
	if err != nil || n != 2 {
		t.Fatalf("write: %d, %v", n, err)
	}
	if _, err := s.Write("file", strings.NewReader("Z"), 1, pairs.WithOffset(-1)); err == nil {
		t.Error("negative offset accepted")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "abXYef" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := s.Write("file", strings.NewReader("Z"), 1); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "Z" {
		t.Fatalf("overwrite: %q, %v", got, err)
	}
}

func TestNewStoragerFromMap(t *testing.T) {
	dir := t.TempDir()
	opts := map[string]interface{}{"work_dir": dir}
	s, err := services.NewStoragerFromMap(Type, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write("via-map", strings.NewReader("local"), 5); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "via-map")); err != nil || string(data) != "local" {
		t.Fatalf("read file in configured work_dir: %q, %v", data, err)
	}
}

func TestNewStoragerFromString(t *testing.T) {
	dir := t.TempDir()
	s, err := services.NewStoragerFromString("fs://?work_dir=" + dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write("via-string", strings.NewReader("local"), 5); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "via-string")); err != nil || string(data) != "local" {
		t.Fatalf("unexpected file contents: %q, %v", data, err)
	}
}

func TestAppendOffset(t *testing.T) {
	s, err := NewStorager(pairs.WithWorkDir(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write("file", strings.NewReader("abc"), 3); err != nil {
		t.Fatal(err)
	}
	// Stat returns an appendable object without an offset.
	o, err := s.Stat("file")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		size, n, offset int64
		err             error
	}{{2, 2, 5, nil}, {4, 2, 7, services.ErrUnexpected}} {
		n, err := s.WriteAppend(o, strings.NewReader("de"), tc.size)
		if n != tc.n || !errors.Is(err, tc.err) {
			t.Fatalf("append: %d, %v", n, err)
		}
		if got, _ := o.GetAppendOffset(); got != tc.offset {
			t.Fatalf("offset %d, want %d", got, tc.offset)
		}
	}
}
