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
	if os.Getenv("STORAGE_MINIO_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_MINIO_INTEGRATION_TEST is not 'on', skipped")
	}
	return setupTest(t)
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

func TestWriteChecks(t *testing.T) {
	s := transferStore(t)
	const md5 = "kAFQmDzST7DWlj99KOF/cg==" // "abc"
	if _, err := s.Write("short", strings.NewReader("abc"), 5); err == nil {
		t.Fatal("accepted a short source")
	}
	if _, err := s.Stat("short"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("short source published: %v", err)
	}
	if _, err := s.Write("md5", strings.NewReader("abc"), 3, pairs.WithContentMd5(md5)); err != nil {
		t.Fatalf("valid MD5: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Delete("md5"); err != nil {
			t.Error(err)
		}
	})
	if _, err := s.Write("md5", strings.NewReader("abd"), 3, pairs.WithContentMd5(md5)); err == nil {
		t.Fatal("accepted a mismatched MD5")
	}
	if _, err := s.Write("md5", strings.NewReader("abc"), 3, pairs.WithContentMd5("bad")); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatalf("invalid MD5: %v", err)
	}
	if got := readAll(t, s, "md5"); got != "abc" {
		t.Fatalf("rejected write replaced the object: %q", got)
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
		it, err := s.List(path, pairs.WithListMode(types.ListModePart))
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
	checkUploads(2)

	// Every part except the last needs at least 5 MiB.
	big := bytes.Repeat([]byte("a"), 5<<20)
	var progress int
	src := bytes.NewReader(append(big, 'z'))
	n, p, err := s.WriteMultipart(first, src, int64(len(big)), 0, pairs.WithIoCallback(func(b []byte) { progress += len(b) }))
	if err != nil || n != int64(len(big)) || progress != len(big) || src.Len() != 1 {
		t.Fatalf("first part: %d, %v", n, err)
	}
	if _, _, err := s.WriteMultipart(other, strings.NewReader("abc"), 5, 0); err == nil {
		t.Fatal("accepted a short part")
	}
	if _, _, err := s.WriteMultipart(other, strings.NewReader("abd"), 3, 0, pairs.WithContentMd5("kAFQmDzST7DWlj99KOF/cg==")); err == nil {
		t.Fatal("accepted a mismatched part MD5")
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
	_, small, err := reopened.WriteMultipart(o, strings.NewReader("tail"), 4, 1)
	if err != nil {
		t.Fatal(err)
	}
	it, err := reopened.ListMultipart(reopened.Create(path, id))
	if err != nil {
		t.Fatal(err)
	}
	a, err := it.Next()
	if err != nil || a.Index != 0 || a.Size != int64(len(big)) {
		t.Fatalf("first listed part: %v", err)
	}
	b, err := it.Next()
	if err != nil || b.Index != 1 || b.Size != 4 {
		t.Fatalf("second listed part: %v", err)
	}
	if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal("extra part")
	}
	parts := []*types.Part{small, p}
	if err := reopened.CompleteMultipart(o, parts); err != nil {
		t.Fatal(err)
	}
	if parts[0] != small || !o.Mode.IsRead() || o.Mode.IsPart() {
		t.Fatal("changed input slice order or incorrect object mode")
	}
	var tail bytes.Buffer
	if _, err := s.Read(path, &tail, pairs.WithOffset(int64(len(big))-2), pairs.WithSize(5)); err != nil || tail.String() != "aatai" {
		t.Fatalf("read across parts %q: %v", tail.String(), err)
	}
	checkUploads(0)
	out, err := s.Stat(path)
	if err != nil || out.MustGetContentType() != "text/plain" || out.MustGetContentLength() != int64(len(big))+4 {
		t.Fatalf("published object: %v", err)
	}
}

func TestSmallPart(t *testing.T) {
	s := transferStore(t)
	const name = "small"
	o, err := s.CreateMultipart(name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Delete(name, pairs.WithMultipartID(o.MustGetMultipartID())); err != nil {
			t.Error(err)
		}
	})
	var parts []*types.Part
	for i, data := range []string{"ab", "cd"} {
		_, p, err := s.WriteMultipart(o, strings.NewReader(data), 2, i)
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, p)
	}
	// S3 rejects a non-final part below 5 MiB when completing.
	if err := s.CompleteMultipart(o, parts); err == nil {
		t.Fatal("accepted a small non-final part")
	}
	if !o.Mode.IsPart() {
		t.Fatal("failed completion changed the object mode")
	}
	if err := s.CompleteMultipart(o, parts[:1]); err != nil {
		t.Fatalf("single small part: %v", err)
	}
	if got := readAll(t, s, name); got != "ab" {
		t.Fatalf("published %q", got)
	}
	if err := s.Delete(name); err != nil {
		t.Fatal(err)
	}
}
