package hdfs

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"testing/fstest"

	"github.com/colinmarc/hdfs/v2"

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
		status := &listDirInput{rp: "/root/sub", prefix: "sub/", dir: reader, ObjectPathCursor: types.ObjectPathCursor{After: token}}
		return types.NewObjectIterator(context.Background(), s.listDirNext, status), reader
	}
	first, _ := list("", io.EOF)
	if _, err := first.Next(); err != nil {
		t.Fatal(err)
	}
	it, d := list(first.ContinuationToken(), io.EOF)
	for _, want := range []string{"b", "c"} {
		o, err := it.Next()
		if err != nil || o.Path != "sub/"+want || o.ID != "/root/sub/"+want || it.ContinuationToken() != o.Path {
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
	failed, d := list("sub/b", io.ErrUnexpectedEOF)
	if _, err := failed.Next(); !errors.Is(err, io.ErrUnexpectedEOF) || !d.closed {
		t.Fatalf("read failure: %v", err)
	}
}

type closeFunc func() error

func (fn closeFunc) Close() error { return fn() }

func TestCloseWriter(t *testing.T) {
	calls := 0
	retry := closeFunc(func() error {
		calls++
		if calls == 1 {
			return &os.PathError{Op: "create", Path: "/file", Err: hdfs.ErrReplicating}
		}
		return nil
	})
	if err := closeWriter(context.Background(), retry); err != nil || calls != 2 {
		t.Fatalf("retry: %d calls, %v", calls, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls = 0
	if err := closeWriter(ctx, retry); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("cancellation: %d calls, %v", calls, err)
	}
	if err := closeWriter(ctx, closeFunc(func() error { return io.ErrClosedPipe })); err != io.ErrClosedPipe {
		t.Fatalf("permanent error: %v", err)
	}
}
