package tests

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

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

func TestBlocker(t *testing.T) {
	tests.TestBlocker(t, transferStore(t))
}

func TestPager(t *testing.T) {
	tests.TestPager(t, transferStore(t), 512)
}

func TestBlockTransferSizes(t *testing.T) {
	s := transferStore(t)
	o, err := s.CreateBlock("sizes.bin")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Delete(o.Path)) })

	// Cross the in-memory limit so the SDK also reads a disk-backed body.
	data := bytes.Repeat([]byte{'x'}, (8<<20)+1)
	n, err := s.WriteBlock(o, bytes.NewReader(data), int64(len(data)), "01")
	require.NoError(t, err)
	require.Equal(t, int64(len(data)), n)
	n, err = s.WriteBlock(o, nil, 0, "02")
	require.NoError(t, err)
	require.Zero(t, n)
	require.NoError(t, s.CombineBlock(o, []string{"01", "02"}))
	var buf bytes.Buffer
	_, err = s.Read(o.Path, &buf)
	require.NoError(t, err)
	require.True(t, bytes.Equal(data, buf.Bytes()))
}

func TestPageMaxUpdate(t *testing.T) {
	s := transferStore(t)
	const size = 4 << 20
	o, err := s.CreatePage("max-update.bin", pairs.WithSize(size+512))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Delete(o.Path)) })
	data := bytes.Repeat([]byte{'p'}, size)
	n, err := s.WritePage(o, bytes.NewReader(data), size, 512)
	require.NoError(t, err)
	require.Equal(t, int64(size), n)
	var buf bytes.Buffer
	_, err = s.Read(o.Path, &buf)
	require.NoError(t, err)
	require.Equal(t, size+512, buf.Len())
	require.Equal(t, make([]byte, 512), buf.Bytes()[:512])
	require.True(t, bytes.Equal(data, buf.Bytes()[512:]))
}

// Azure keeps the published bytes readable while new versions are staged.
func TestBlockPublication(t *testing.T) {
	s := transferStore(t)
	const key = "block/á +%?#.bin"
	o, err := s.CreateBlock(key)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Delete(key)) })
	it, err := s.ListBlock(o)
	require.NoError(t, err)
	_, err = it.Next()
	require.ErrorIs(t, err, types.IterateDone)

	for _, id := range []string{"01", "02"} {
		_, err = s.WriteBlock(o, strings.NewReader(id), 2, id)
		require.NoError(t, err)
	}
	require.NoError(t, s.CombineBlock(o, []string{"01", "02"}))
	o, err = s.CreateBlock(key)
	require.NoError(t, err)
	_, err = s.WriteBlock(o, strings.NewReader("new"), 3, "01")
	require.NoError(t, err)
	_, err = s.WriteBlock(o, strings.NewReader("x"), 3, "01")
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.Error(t, s.CombineBlock(o, []string{"03"}))
	var buf bytes.Buffer
	_, err = s.Read(key, &buf)
	require.NoError(t, err)
	require.Equal(t, "0102", buf.String())

	current, err := s.Stat(key, pairs.WithObjectMode(types.ModeBlock))
	require.NoError(t, err)
	require.True(t, current.Mode.IsBlock())
	it, err = s.ListBlock(current)
	require.NoError(t, err)
	for _, want := range []types.Block{{ID: "01", Size: 3}, {ID: "02", Size: 2}} {
		b, err := it.Next()
		require.NoError(t, err)
		require.Equal(t, &want, b)
	}
	_, err = it.Next()
	require.ErrorIs(t, err, types.IterateDone)
	require.NoError(t, s.CombineBlock(current, []string{"01", "02", "01"}, pairs.WithContentType("text/plain")))
	buf.Reset()
	_, err = s.Read(key, &buf)
	require.NoError(t, err)
	require.Equal(t, "new02new", buf.String())
	result, err := s.Stat(key)
	require.NoError(t, err)
	require.Equal(t, "text/plain", result.MustGetContentType())
	_, err = s.Stat(key, pairs.WithObjectMode(types.ModePage))
	require.ErrorIs(t, err, services.ErrObjectModeInvalid)
}

func TestPageReplacement(t *testing.T) {
	s := transferStore(t)
	const key = "page.bin"
	o, err := s.CreatePage(key, pairs.WithSize(1024))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Delete(key)) })
	_, err = s.WritePage(o, bytes.NewReader(bytes.Repeat([]byte{'a'}, 1024)), 1024, 0)
	require.NoError(t, err)
	_, err = s.CreatePage(key, pairs.WithSize(512), pairs.WithContentType("application/octet-stream"))
	require.NoError(t, err)
	var buf bytes.Buffer
	_, err = s.Read(key, &buf)
	require.NoError(t, err)
	require.Equal(t, make([]byte, 512), buf.Bytes())
	current, err := s.Stat(key, pairs.WithObjectMode(types.ModePage))
	require.NoError(t, err)
	require.True(t, current.Mode.IsPage())
	require.Equal(t, int64(512), current.MustGetContentLength())
	_, err = s.WritePage(current, bytes.NewReader(bytes.Repeat([]byte{'x'}, 512)), 512, 0)
	require.NoError(t, err)
	_, err = s.WritePage(current, strings.NewReader("short"), 512, 0)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	it, err := s.List("")
	require.NoError(t, err)
	listed, err := it.Next()
	require.NoError(t, err)
	require.True(t, listed.Mode.IsPage())
	buf.Reset()
	_, err = s.Read(key, &buf)
	require.NoError(t, err)
	require.Equal(t, bytes.Repeat([]byte{'x'}, 512), buf.Bytes())
}
