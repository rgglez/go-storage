package tests

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func transferStore(t *testing.T) types.Storager {
	t.Helper()
	if os.Getenv("STORAGE_AZBLOB_INTEGRATION_TEST") != "on" {
		t.Skip("Azure Blob integration disabled")
	}
	return setupTest(t)
}

func TestCopier(t *testing.T) {
	store := transferStore(t)
	tests.TestCopier(t, store)
	tests.TestCopierWithVirtualDir(t, store)
}

func TestMultiparter(t *testing.T) {
	tests.TestMultiparter(t, transferStore(t))
}

func TestCopyObject(t *testing.T) {
	s := transferStore(t)
	const src, dst = "src/á +%?#.txt", "dst/ñ +%?#.txt"
	if _, err := s.Write(src, strings.NewReader("data"), 4, pairs.WithContentType("text/plain")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, key := range []string{src, dst} {
			if err := s.Delete(key); err != nil {
				t.Error(err)
			}
		}
	})
	if err := s.CopyWithContext(t.Context(), src, dst); err != nil {
		t.Fatal(err)
	}
	if err := s.Copy("missing", dst); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("missing source: %v", err)
	}
	for _, key := range []string{src, dst} {
		o, err := s.Stat(key)
		if err != nil || o.MustGetContentType() != "text/plain" {
			t.Fatalf("metadata %s: %v", key, err)
		}
		var buf bytes.Buffer
		if _, err = s.Read(key, &buf); err != nil || buf.String() != "data" {
			t.Fatalf("read %s: %v", key, err)
		}
	}
}

func TestIndependentUploads(t *testing.T) {
	s := transferStore(t)
	const path = "nested/á?# +%.txt"
	if _, err := s.Write(path, strings.NewReader("old"), 3); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Delete(path); err != nil {
			t.Error(err)
		}
	})
	start := func() *types.Object {
		o, err := s.CreateMultipart(path, pairs.WithContentType("text/plain"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := s.Delete(path, pairs.WithMultipartID(o.MustGetMultipartID())); err != nil {
				t.Error(err)
			}
		})
		return o
	}
	checkData := func(want string) {
		var buf bytes.Buffer
		n, err := s.Read(path, &buf)
		if err != nil || buf.String() != want || n != int64(len(want)) {
			t.Fatalf("read %q, want %q: %v", buf.String(), want, err)
		}
	}
	first, other := start(), start()
	if first.MustGetMultipartID() == other.MustGetMultipartID() {
		t.Fatal("duplicate upload ID")
	}
	checkUploads := func(want int) {
		it, err := s.List("nested/á", pairs.WithListMode(types.ListModePart))
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for {
			o, err := it.Next()
			if errors.Is(err, types.IterateDone) {
				break
			}
			if err != nil || o.Path != path || !o.Mode.IsPart() {
				t.Fatalf("upload listing: %v", err)
			}
			count++
		}
		if count != want {
			t.Fatalf("got %d pending uploads, want %d", count, want)
		}
	}
	checkUploads(2)
	var progress bytes.Buffer
	src := strings.NewReader("abcdef")
	n, p, err := s.WriteMultipart(first, src, 3, 0, pairs.WithIoCallback(func(b []byte) { progress.Write(b) }), pairs.WithContentMd5("kAFQmDzST7DWlj99KOF/cg=="))
	if err != nil || n != 3 || progress.String() != "abc" || src.Len() != 3 {
		t.Fatalf("first part: %d, %v", n, err)
	}
	if _, _, err := s.WriteMultipart(first, strings.NewReader("xyz"), 3, 1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.WriteMultipart(other, strings.NewReader("bad"), 3, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.CompleteMultipart(other, []*types.Part{p}); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatalf("foreign part: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := s.Delete(path, pairs.WithMultipartID(other.MustGetMultipartID())); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.WriteMultipart(other, strings.NewReader("bad"), 3, 0); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("aborted write: %v", err)
	}
	checkData("old")
	checkUploads(1)

	// Recreate the client and recover the session using only the key and ID.
	reopened := storeAt(t, s.Metadata().WorkDir)
	id := pairs.WithMultipartID(first.MustGetMultipartID())
	o, err := reopened.Stat(path, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := reopened.WriteMultipart(o, strings.NewReader("def"), 3, 1); err != nil {
		t.Fatal(err)
	}
	it, err := reopened.ListMultipart(reopened.Create(path, id))
	if err != nil {
		t.Fatal(err)
	}
	a, err := it.Next()
	if err != nil || a.Index != 0 || a.ETag != p.ETag {
		t.Fatalf("first listed part: %v", err)
	}
	b, err := it.Next()
	if err != nil || b.Index != 1 || b.Size != 3 {
		t.Fatalf("second listed part: %v", err)
	}
	if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal("extra part")
	}
	parts := []*types.Part{b, a}
	if err := reopened.CompleteMultipart(o, parts); err != nil {
		t.Fatal(err)
	}
	if parts[0] != b || !o.Mode.IsRead() || o.Mode.IsPart() {
		t.Fatal("changed input slice order or incorrect object mode")
	}
	checkData("abcdef")
	checkUploads(0)
	if _, err := s.Stat(path, id); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("stage not removed: %v", err)
	}
	out, err := s.Stat(path)
	if err != nil || out.MustGetContentType() != "text/plain" {
		t.Fatalf("content type lost: %v", err)
	}
}

func TestEmptyPart(t *testing.T) {
	s := transferStore(t)
	const name = "empty"
	o, err := s.CreateMultipart(name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Delete(name, pairs.WithMultipartID(o.MustGetMultipartID())); err != nil {
			t.Error(err)
		}
		if err := s.Delete(name); err != nil {
			t.Error(err)
		}
	})
	n, p, err := s.WriteMultipart(o, nil, 0, 0)
	if err != nil || n != 0 {
		t.Fatalf("empty part: %d %v", n, err)
	}
	if err = s.CompleteMultipart(o, []*types.Part{p}); err != nil {
		t.Fatal(err)
	}
	result, err := s.Stat(name)
	if err != nil || result.MustGetContentLength() != 0 {
		t.Fatalf("expected empty blob: %v", err)
	}
}
