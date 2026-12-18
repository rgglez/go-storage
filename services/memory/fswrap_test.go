package memory

import (
	"errors"
	"io"
	"io/fs"
	"testing"

	"github.com/rgglez/go-storage/v5/pkg/fswrap"
)

func readTwo(t *testing.T, f io.Reader, want string) {
	t.Helper()
	var p [2]byte
	n, err := f.Read(p[:])
	if n != len(want) || string(p[:n]) != want || err != nil {
		t.Fatalf("read %q (%v), want %q", p[:n], err, want)
	}
}

func TestWrapperRead(t *testing.T) {
	f, err := fswrap.Fs(newFile(t)).Open("a/x")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	readTwo(t, f, "ab")
	readTwo(t, f, "cd")
	readTwo(t, f, "ef")
	if n, err := f.Read(make([]byte, 2)); n != 0 || err != io.EOF {
		t.Fatalf("end: %d, %v", n, err)
	}
}

func TestHTTPFile(t *testing.T) {
	f, err := fswrap.HttpFs(newFile(t)).Open("/a/x")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	readTwo(t, f, "ab")
	readTwo(t, f, "cd")
	if pos, err := f.Seek(-2, io.SeekEnd); pos != 4 || err != nil {
		t.Fatalf("seek: %d, %v", pos, err)
	}
	for _, whence := range []int{io.SeekStart, io.SeekCurrent, io.SeekEnd, 100} {
		if _, err := f.Seek(-7, whence); err == nil {
			t.Errorf("invalid seek accepted (%d)", whence)
		}
	}
	readTwo(t, f, "ef")
	if n, err := f.Read(make([]byte, 2)); n != 0 || err != io.EOF {
		t.Fatalf("end: %d, %v", n, err)
	}
	if _, err := f.Seek(1, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	readTwo(t, f, "bc")
}

func TestHTTPDirectory(t *testing.T) {
	s := newFile(t)
	if _, err := s.Write("a/y", nil, 0); err != nil {
		t.Fatal(err)
	}
	d, err := fswrap.HttpFs(s).Open("/a")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	names := map[string]bool{}
	for i := 0; i < 2; i++ {
		info, err := d.Readdir(1)
		if err != nil || len(info) != 1 {
			t.Fatalf("readdir: %v, %v", info, err)
		}
		names[info[0].Name()] = true
	}
	if !names["x"] || !names["y"] {
		t.Errorf("entries: %v", names)
	}
	if _, err := d.Readdir(1); err != io.EOF {
		t.Errorf("end: %v", err)
	}
	if entries, err := d.Readdir(0); len(entries) != 0 || err != nil {
		t.Errorf("readdir all: %v, %v", entries, err)
	}
}

func TestWrapperSub(t *testing.T) {
	sub, err := fs.Sub(fswrap.Fs(newFile(t)), "a")
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(sub, "x")
	if err != nil || string(data) != "abcdef" {
		t.Fatalf("read: %q, %v", data, err)
	}
	if _, err := sub.Open("../a/x"); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("invalid path: %v", err)
	}
	es, err := fs.ReadDir(sub, ".")
	if err != nil || len(es) != 1 || es[0].Name() != "x" {
		t.Fatalf("entries: %v, %v", es, err)
	}
}
