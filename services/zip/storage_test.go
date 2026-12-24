// Copyright The go-storage Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package zip

import (
	archive "archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

type member struct {
	name, data string
	method     uint16
}

var modified = time.Date(2026, 1, 2, 3, 4, 6, 0, time.UTC)

func makeArchive(t *testing.T, items ...member) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "test archive.zip")
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	w := archive.NewWriter(f)
	for _, item := range items {
		out, err := w.CreateHeader(&archive.FileHeader{Name: item.name, Method: item.method, Modified: modified})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = io.WriteString(out, item.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(w.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	return name
}

func fixture(t *testing.T) string {
	t.Helper()
	return makeArchive(t, member{"dir/", "", archive.Store}, member{"world.txt", "world!", archive.Store},
		member{"dir/hello.txt", "hello,", archive.Deflate}, member{"dir/uno/niño.txt", "niño", archive.Deflate},
		member{"dir/empty", "", archive.Deflate}, member{"dir2/other", "other", archive.Store})
}

func opened(t *testing.T, store types.Storager, err error) types.Storager {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.(io.Closer).Close(); err != nil {
			t.Error(err)
		}
	})
	return store
}

func openTest(t *testing.T, filename string, opts ...types.Pair) types.Storager {
	t.Helper()
	st, err := NewStorager(append([]types.Pair{pairs.WithName(filename)}, opts...)...)
	return opened(t, st, err)
}

func listPaths(t *testing.T, st types.Storager, path string, opts ...types.Pair) []string {
	t.Helper()
	it, err := st.List(path, opts...)
	if err != nil {
		t.Fatal(err)
	}
	var result []string
	for {
		o, err := it.Next()
		if errors.Is(err, types.IterateDone) {
			return result
		}
		if err != nil {
			t.Fatal(err)
		}
		result = append(result, o.Path)
	}
}

func TestArchiveNameAndWorkDir(t *testing.T) {
	st := openTest(t, fixture(t), pairs.WithWorkDir("/dir/"))
	if got := listPaths(t, st, ""); !slices.Equal(got, []string{"hello.txt", "uno/niño.txt", "empty"}) {
		t.Fatal(got)
	}
	if _, err := st.Stat("world.txt"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatal(err)
	}
	var b strings.Builder
	if n, err := st.Read("hello.txt", &b); err != nil || n != 6 || b.String() != "hello," {
		t.Fatal(n, b.String(), err)
	}
}

func TestArchiveConnection(t *testing.T) {
	name := fixture(t)
	st, err := services.NewStoragerFromString("zip://" + name + "/dir/")
	opened(t, st, err)
	o, err := st.Stat("hello.txt")
	if err != nil || o.Path != "hello.txt" || o.ID != "dir/hello.txt" || o.MustGetContentLength() != 6 || !o.MustGetLastModified().Equal(modified) {
		t.Fatal(o, err)
	}
}

func TestFactoryPaths(t *testing.T) {
	name := filepath.Join(t.TempDir(), "Kelvin.ZIP")
	if err := os.Rename(fixture(t), name); err != nil {
		t.Fatal(err)
	}
	st, err := services.NewStoragerFromString("zip://" + name + "/dir/")
	opened(t, st, err)
	if st.Metadata().WorkDir != "/dir/" {
		t.Fatal(st.Metadata())
	}
	st, err = services.NewStoragerFromMap(Type, map[string]any{"name": name, "work_dir": "dir"}, WithDefaultStoragePairs(types.DefaultStoragePairs{Read: []types.Pair{pairs.WithSize(2)}}))
	opened(t, st, err)
	var b strings.Builder
	if _, err := st.Read("hello.txt", &b); err != nil || b.String() != "he" {
		t.Fatal(b.String(), err)
	}
	st = openTest(t, "missing", pairs.WithEndpoint("file:"+name))
	if m := st.Metadata(); m.Name != name || m.WorkDir != "/" || m.Service != Type {
		t.Fatal(m)
	}
}

func TestReadOnly(t *testing.T) {
	st := openTest(t, fixture(t))
	f := st.Features()
	if !f.Read || !f.Stat || !f.List || !f.Metadata || f.Write || f.Delete || f.Create {
		t.Fatal(f)
	}
	if st.Create("x") != nil {
		t.Fatal("create should be disabled")
	}
	if _, err := st.Write("x", nil, 0); !errors.Is(err, types.ErrNotImplemented) {
		t.Fatal(err)
	}
	if err := st.Delete("world.txt"); !errors.Is(err, types.ErrNotImplemented) {
		t.Fatal(err)
	}
	if svc, err := NewServicer(); svc != nil || !errors.Is(err, types.ErrNotImplemented) {
		t.Fatal(svc, err)
	}
	if _, err := st.Stat("world.txt"); err != nil {
		t.Fatal(err)
	}
}

func TestArchiveListing(t *testing.T) {
	st := openTest(t, fixture(t))
	dir := pairs.WithListMode(types.ListModeDir)
	if got := listPaths(t, st, "dir/"); !slices.Equal(got, []string{"dir/", "dir/hello.txt", "dir/uno/niño.txt", "dir/empty"}) {
		t.Fatal(got)
	}
	if got := listPaths(t, st, "", dir); !slices.Equal(got, []string{"dir/", "world.txt", "dir2/"}) {
		t.Fatal(got)
	}
	if got := listPaths(t, st, "dir", dir); !slices.Equal(got, []string{"dir/hello.txt", "dir/uno/", "dir/empty"}) {
		t.Fatal(got)
	}
	if _, err := st.List("", pairs.WithListMode(types.ListModePart)); !errors.Is(err, services.ErrListModeInvalid) {
		t.Fatal(err)
	}
	for _, name := range []string{"dir", "dir/uno"} {
		o, err := st.Stat(name, pairs.WithObjectMode(types.ModeDir))
		if err != nil || !o.Mode.IsDir() || o.Path != name+"/" {
			t.Fatal(o, err)
		}
		if _, err := st.Read(name, io.Discard); !errors.Is(err, services.ErrObjectModeInvalid) {
			t.Fatal(err)
		}
	}
	o, err := st.Stat("world.txt")
	if err != nil {
		t.Fatal(err)
	}
	o.Path = "changed"
	o.SetContentLength(99)
	if o, err = st.Stat("world.txt"); err != nil || o.Path != "world.txt" || o.MustGetContentLength() != 6 {
		t.Fatal(o, err)
	}
}

func TestArchiveManyEntries(t *testing.T) {
	items := make([]member, 520)
	for i := range items {
		items[i].name = fmt.Sprintf("nested/%03d", i)
	}
	st := openTest(t, makeArchive(t, items...))
	got := listPaths(t, st, "nested/", pairs.WithListMode(types.ListModePrefix))
	if len(got) != len(items) {
		t.Fatal(len(got))
	}
	for i, key := range got {
		if items[i].name != key {
			t.Fatal(i, key)
		}
	}
	if dirs := listPaths(t, st, "", pairs.WithListMode(types.ListModeDir)); !slices.Equal(dirs, []string{"nested/"}) {
		t.Fatal(dirs)
	}
}

func TestArchiveRanges(t *testing.T) {
	st := openTest(t, fixture(t))
	for _, tc := range []struct {
		path         string
		offset, size int64
		want         string
	}{
		{"world.txt", 1, 2, "or"}, {"world.txt", 4, 10, "d!"}, {"dir/hello.txt", 2, 2, "ll"},
		{"dir/hello.txt", 4, 2, "o,"}, {"dir/hello.txt", 6, 5, ""}, {"dir/hello.txt", 7, 5, ""},
		{"dir/hello.txt", 0, 0, ""}, {"dir/empty", 0, 2, ""},
	} {
		var b, cb strings.Builder
		n, err := st.Read(tc.path, &b, pairs.WithOffset(tc.offset), pairs.WithSize(tc.size), pairs.WithIoCallback(func(p []byte) { cb.Write(p) }))
		if err != nil || n != int64(len(tc.want)) || b.String() != tc.want || cb.String() != tc.want {
			t.Fatalf("%+v: %q, callback %q, %d, %v", tc, b.String(), cb.String(), n, err)
		}
	}
	for _, p := range []types.Pair{pairs.WithOffset(-1), pairs.WithSize(-1)} {
		if _, err := st.Read("world.txt", io.Discard, p); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Fatal(err)
		}
	}
	if _, err := st.Read("missing", io.Discard); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatal(err)
	}
}

func TestArchiveChecksum(t *testing.T) {
	name := makeArchive(t, member{"key", "payload", archive.Store})
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(name, bytes.Replace(data, []byte("payload"), []byte("damaged"), 1), 0600); err != nil {
		t.Fatal(err)
	}
	st := openTest(t, name)
	for _, opts := range [][]types.Pair{nil, {pairs.WithSize(7)}, {pairs.WithOffset(1), pairs.WithSize(6)}} {
		if _, err := st.Read("key", io.Discard, opts...); !errors.Is(err, archive.ErrChecksum) {
			t.Fatal(err)
		}
	}
}

func TestInvalidArchive(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.zip")
	if err := os.WriteFile(bad, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		want error
	}{
		{"", services.ErrRestrictionDissatisfied},
		{bad, archive.ErrFormat},
		{bad + "missing", os.ErrNotExist},
		{makeArchive(t, member{"../escape", "", 0}), archive.ErrInsecurePath},
		{makeArchive(t, member{"/outside", "", 0}), archive.ErrInsecurePath},
		{makeArchive(t, member{"a", "", 0}, member{"a", "", 0}), archive.ErrFormat},
	} {
		st, err := NewStorager(pairs.WithName(tc.name))
		var init services.InitError
		if st != nil || !errors.As(err, &init) || init.Op != "new_storager" || !errors.Is(err, tc.want) {
			t.Fatalf("%q: %v, %v", tc.name, st, err)
		}
	}
	st := openTest(t, makeArchive(t))
	if got := listPaths(t, st, ""); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestInvalidMember(t *testing.T) {
	for _, tc := range []struct {
		name  string
		mode  os.FileMode
		flags uint16
		want  error
	}{
		{"link", os.ModeSymlink, 0, services.ErrCapabilityInsufficient},
		{"link/", os.ModeSymlink, 0, services.ErrCapabilityInsufficient},
		{"encrypted", 0, 1, services.ErrCapabilityInsufficient},
		{"C:/file", 0, 0, archive.ErrInsecurePath},
		{"dir\\file", 0, 0, archive.ErrInsecurePath},
	} {
		var buf bytes.Buffer
		w := archive.NewWriter(&buf)
		h := &archive.FileHeader{Name: "docs/" + tc.name, Flags: tc.flags}
		h.SetMode(tc.mode)
		if _, err := w.CreateHeader(h); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(t.TempDir(), "invalid.zip")
		if err := os.WriteFile(name, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		st, err := NewStorager(pairs.WithName(name), pairs.WithWorkDir("docs/"))
		if st != nil {
			st.(io.Closer).Close()
		}
		if st != nil || !errors.Is(err, tc.want) {
			t.Errorf("%q: got %v, want %v", tc.name, err, tc.want)
		}
	}
}

type failingWriter struct{}

func (w failingWriter) Write(p []byte) (int, error) { return 1, io.ErrClosedPipe }

func TestReadErrorsAndClose(t *testing.T) {
	st := openTest(t, fixture(t))
	var got strings.Builder
	n, err := st.Read("world.txt", failingWriter{}, pairs.WithIoCallback(func(p []byte) { got.Write(p) }))
	if n != 1 || got.String() != "w" || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(n, got.String(), err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := st.ReadWithContext(ctx, "world.txt", io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := st.(io.Closer).Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Read("world.txt", io.Discard); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	if _, err := st.Stat("world.txt"); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	if _, err := st.List(""); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
}

func TestConcurrentReads(t *testing.T) {
	data := strings.Repeat("abcdef", 50000)
	st := openTest(t, makeArchive(t, member{"key", data, archive.Deflate}))
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			start := i * 30000
			var b strings.Builder
			_, err := st.Read("key", &b, pairs.WithOffset(int64(start)))
			if err != nil || b.String() != data[start:] {
				t.Errorf("offset %d: %d bytes, %v", start, b.Len(), err)
			}
		})
	}
	wg.Wait()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n, err := st.ReadWithContext(ctx, "key", io.Discard, pairs.WithIoCallback(func([]byte) { cancel() }))
	if !errors.Is(err, context.Canceled) || n <= 0 || n >= int64(len(data)) {
		t.Fatal(n, err)
	}
}

func TestResumeListing(t *testing.T) {
	// The repeated parent crosses the internal 256-entry page boundary.
	items := []member{{name: "nested/a"}}
	for i := 0; i < 255; i++ {
		items = append(items, member{name: fmt.Sprintf("file-%03d", i)})
	}
	items = append(items, member{name: "nested/b"}, member{name: "last"})
	st := openTest(t, makeArchive(t, items...))
	for _, mode := range []types.ListMode{types.ListModePrefix, types.ListModeDir} {
		m := pairs.WithListMode(mode)
		it, err := st.List("", m)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 256; i++ {
			if _, err := it.Next(); err != nil {
				t.Fatal(err)
			}
		}
		if it.ContinuationToken() == "" {
			t.Fatal("missing checkpoint")
		}
		got := listPaths(t, st, "", m, pairs.WithContinuationToken(it.ContinuationToken()))
		want := []string{"nested/b", "last"}
		if mode.IsDir() {
			want = want[1:]
		}
		if !slices.Equal(got, want) {
			t.Fatal(got)
		}
	}
	it, err := st.List("", pairs.WithContinuationToken("missing"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = it.Next(); !errors.Is(err, types.ErrInvalidContinuationToken) {
		t.Fatal(err)
	}
}
