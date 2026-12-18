package memory

import (
	"bytes"
	"errors"
	"io"
	"math"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func newFile(t *testing.T) types.Storager {
	t.Helper()
	s, err := NewStorager()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Write("a/x", strings.NewReader("abcdef"), 6); err != nil {
		t.Fatal(err)
	}
	return s
}

func checkBytes(t *testing.T, s types.Storager, path, want string, opts ...types.Pair) {
	t.Helper()
	var b bytes.Buffer
	n, err := s.Read(path, &b, opts...)
	if err != nil || b.String() != want || n != int64(len(want)) {
		t.Fatalf("read %s: got %q (%d, %v), want %q", path, b.String(), n, err, want)
	}
}

func TestPartialIO(t *testing.T) {
	s := newFile(t)
	t.Run("write", func(t *testing.T) {
		n, err := s.Write("short", iotest.OneByteReader(strings.NewReader("abcdef!")), 6)
		if n != 6 || err != nil {
			t.Fatalf("write: %d, %v", n, err)
		}
		checkBytes(t, s, "short", "abcdef")
	})
	t.Run("append", func(t *testing.T) {
		o, err := s.CreateAppend("append")
		if err != nil {
			t.Fatal(err)
		}
		n, err := s.WriteAppend(o, iotest.OneByteReader(strings.NewReader("abc")), 3)
		if n != 3 || err != nil {
			t.Errorf("append: %d, %v", n, err)
		}
		fail := errors.New("read failed")
		if _, err = s.WriteAppend(o, io.MultiReader(strings.NewReader("X"), iotest.ErrReader(fail)), 2); !errors.Is(err, fail) {
			t.Errorf("append error: %v", err)
		}
		checkBytes(t, s, "append", "abc")
	})
	t.Run("short input", func(t *testing.T) {
		if _, err := s.Write("a/x", strings.NewReader("z"), 2); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("short input: %v", err)
		}
		checkBytes(t, s, "a/x", "abcdef")
	})
}

func TestMoveBetweenDirectories(t *testing.T) {
	s := newFile(t)
	if err := s.Move("a/x", "b/y"); err != nil {
		t.Fatal(err)
	}
	checkBytes(t, s, "b/y", "abcdef")
	for _, path := range []string{"a/x", "a/y"} {
		if _, err := s.Stat(path); !errors.Is(err, services.ErrObjectNotExist) {
			t.Errorf("unexpected %s: %v", path, err)
		}
	}
	if err := s.Move("b/y", "b/y/z"); err == nil {
		t.Fatal("invalid destination accepted")
	}
	checkBytes(t, s, "b/y", "abcdef")
	if err := s.Delete("b/y"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Stat("b/y"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Errorf("delete after move: %v", err)
	}
}

func TestReadRanges(t *testing.T) {
	s := newFile(t)
	checkBytes(t, s, "a/x", "abcdef", pairs.WithSize(10))
	checkBytes(t, s, "a/x", "ef", pairs.WithOffset(4), pairs.WithSize(math.MaxInt64))
	checkBytes(t, s, "a/x", "", pairs.WithOffset(7))
	for _, opt := range []types.Pair{pairs.WithOffset(-1), pairs.WithSize(-1)} {
		if _, err := s.Read("a/x", io.Discard, opt); err == nil {
			t.Error("negative range accepted")
		}
	}
}

func TestOperationDefaults(t *testing.T) {
	var reads, writes int
	s, err := NewStorager(
		pairs.WithDefaultIoCallback(func(b []byte) { writes += len(b) }),
		WithDefaultStoragePairs(types.DefaultStoragePairs{
			Create: []types.Pair{pairs.WithObjectMode(types.ModeDir)},
			Read:   []types.Pair{pairs.WithSize(2), pairs.WithIoCallback(func(b []byte) { reads += len(b) })},
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Create("folder").Mode.IsDir() {
		t.Fatal("local Create ignored default object mode")
	}
	if _, err := s.Write("file", strings.NewReader("abcd"), 4); err != nil {
		t.Fatal(err)
	}
	checkBytes(t, s, "file", "ab")
	checkBytes(t, s, "file", "bcd", pairs.WithOffset(1), pairs.WithSize(3))
	if writes != 4 || reads != 5 {
		t.Fatalf("callbacks: got writes=%d, reads=%d", writes, reads)
	}
}
