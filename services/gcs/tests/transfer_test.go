package tests

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func transferStore(t *testing.T) types.Storager {
	if os.Getenv("STORAGE_GCS_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_GCS_INTEGRATION_TEST is not 'on', skipped")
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

func readAll(t *testing.T, s types.Storager, path string) string {
	t.Helper()
	var buf bytes.Buffer
	if _, err := s.Read(path, &buf); err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return buf.String()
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
		if got := readAll(t, s, key); got != "data" {
			t.Fatalf("read %s: %q", key, got)
		}
	}
}

func TestShortWrite(t *testing.T) {
	s := transferStore(t)
	if _, err := s.Write("short", strings.NewReader("abc"), 5); err == nil {
		t.Fatal("accepted a short source")
	}
	if _, err := s.Stat("short"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("short source published: %v", err)
	}
	if _, err := s.Write("md5", strings.NewReader("abc"), 3, pairs.WithContentMd5("kAFQmDzST7DWlj99KOF/cg==")); err != nil {
		t.Fatalf("valid MD5: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Delete("md5"); err != nil {
			t.Error(err)
		}
	})
	// fake-gcs-server 1.52.3 does not verify md5Hash. transfer_test.go in the
	// package checks the value sent.
}

func TestListPages(t *testing.T) {
	s := transferStore(t)
	const n = 201
	for i := 0; i < n; i++ {
		key := fmt.Sprintf("many/%03d", i)
		if _, err := s.Write(key, nil, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := s.Delete(key); err != nil {
				t.Error(err)
			}
		})
	}
	for _, mode := range []types.ListMode{types.ListModePrefix, types.ListModeDir} {
		it, err := s.List("many/", pairs.WithListMode(mode))
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < n; i++ {
			o, err := it.Next()
			if err != nil || o.Path != fmt.Sprintf("many/%03d", i) {
				t.Fatalf("mode %v, item %d: %v, %v", mode, i, o, err)
			}
			// The emulator returns all objects in one page. Reopen whenever
			// the service supplies a checkpoint, regardless of page size.
			if token := it.ContinuationToken(); token != "" {
				it, err = s.List("many/", pairs.WithListMode(mode), pairs.WithContinuationToken(token))
				if err != nil {
					t.Fatal(err)
				}
			}
		}
		if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
			t.Fatalf("mode %v: expected end, got %v", mode, err)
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
	first, other := start(), start()
	if first.MustGetMultipartID() == other.MustGetMultipartID() {
		t.Fatal("duplicate upload ID")
	}
	checkUploads(2)
	var progress bytes.Buffer
	src := strings.NewReader("abcdef")
	n, p, err := s.WriteMultipart(first, src, 3, 0, pairs.WithIoCallback(func(b []byte) { progress.Write(b) }), pairs.WithContentMd5("kAFQmDzST7DWlj99KOF/cg=="))
	if err != nil || n != 3 || progress.String() != "abc" || src.Len() != 3 {
		t.Fatalf("first part: %d, %v", n, err)
	}
	stale, err := func() (*types.Part, error) {
		_, p, err := s.WriteMultipart(first, strings.NewReader("xyz"), 3, 1)
		return p, err
	}()
	if err != nil {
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
	if got := readAll(t, s, path); got != "old" {
		t.Fatalf("abort changed the object: %q", got)
	}
	checkUploads(1)

	// Recreate the client and recover the session using only the key and ID.
	reopened := setupAt(t, s.Metadata().WorkDir)
	id := pairs.WithMultipartID(first.MustGetMultipartID())
	o, err := reopened.Stat(path, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := reopened.WriteMultipart(o, strings.NewReader("def"), 3, 1); err != nil {
		t.Fatal(err)
	}
	if err := reopened.CompleteMultipart(o, []*types.Part{stale, p}); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatalf("replaced part: %v", err)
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
	if got := readAll(t, s, path); got != "abcdef" {
		t.Fatalf("published %q", got)
	}
	checkUploads(0)
	if _, err := s.Stat(path, id); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("stage not removed: %v", err)
	}
	// fake-gcs-server 1.52.3 keeps the previous content type when a compose
	// replaces an object. TestComposeTree checks it on a new key.
}

// More than 32 parts need intermediate compose requests.
func TestComposeTree(t *testing.T) {
	s := transferStore(t)
	const name, n = "tree", 70
	o, err := s.CreateMultipart(name, pairs.WithContentType("text/plain"))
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
	var want strings.Builder
	parts := make([]*types.Part, 0, n)
	for i := n - 1; i >= 0; i-- {
		data := fmt.Sprintf("%02d,", i)
		_, p, err := s.WriteMultipart(o, strings.NewReader(data), int64(len(data)), i)
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, p)
	}
	for i := 0; i < n; i++ {
		fmt.Fprintf(&want, "%02d,", i)
	}
	if err := s.CompleteMultipart(o, parts); err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, s, name); got != want.String() {
		t.Fatalf("published %q", got)
	}
	st, err := s.Stat(name)
	if err != nil || st.MustGetContentType() != "text/plain" {
		t.Fatalf("content type lost: %v", err)
	}
	if _, err := s.Stat(name, pairs.WithMultipartID(o.MustGetMultipartID())); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("stage not removed: %v", err)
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
	if err != nil || result.MustGetContentLength() != 0 || result.MustGetContentType() != "application/octet-stream" {
		t.Fatalf("expected empty object with the default type: %v", err)
	}
}
