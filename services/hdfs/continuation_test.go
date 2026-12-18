package hdfs

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"testing/fstest"

	"github.com/rgglez/go-storage/v5/types"
)

type directoryFixture struct {
	entries []os.FileInfo
	final   error
	closed  bool
}

func (d *directoryFixture) Close() error { d.closed = true; return nil }
func (d *directoryFixture) Readdir(int) ([]os.FileInfo, error) {
	if len(d.entries) > 1 {
		item := d.entries[:1]
		d.entries = d.entries[1:]
		return item, nil
	}
	return d.entries, d.final
}

func TestResumeHDFS(t *testing.T) {
	files := fstest.MapFS{"a": {}, "b": {}, "c": {}}
	s := &Storage{}
	list := func(token string, final error) (*types.ObjectIterator, *directoryFixture) {
		t.Helper()
		reader := &directoryFixture{final: final}
		for _, name := range []string{"a", "b", "c"} {
			info, err := files.Stat(name)
			if err != nil {
				t.Fatal(err)
			}
			reader.entries = append(reader.entries, info)
		}
		status := &listDirInput{dir: reader, ObjectPathCursor: types.ObjectPathCursor{After: token}}
		return types.NewObjectIterator(context.Background(), s.listDirNext, status), reader
	}
	first, _ := list("", io.EOF)
	if _, err := first.Next(); err != nil {
		t.Fatal(err)
	}
	it, d := list(first.ContinuationToken(), io.EOF)
	for _, want := range []string{"b", "c"} {
		o, err := it.Next()
		if err != nil || o.Path != want || it.ContinuationToken() != want {
			t.Fatalf("expected %q: %v", want, err)
		}
	}
	if _, err := it.Next(); err != types.IterateDone || !d.closed {
		t.Fatal("reader not exhausted")
	}
	bad, d := list("missing", io.EOF)
	if _, err := bad.Next(); !errors.Is(err, types.ErrInvalidContinuationToken) || !d.closed {
		t.Fatalf("missing token: %v", err)
	}
	failed, d := list("b", io.ErrUnexpectedEOF)
	if _, err := failed.Next(); !errors.Is(err, io.ErrUnexpectedEOF) || !d.closed {
		t.Fatalf("read failure: %v", err)
	}
}
