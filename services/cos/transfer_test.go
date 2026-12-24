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
package cos

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tencentyun/cos-go-sdk-v5"

	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

type fakeObject struct {
	data       []byte
	ctype      string
	appendable bool
}

// fakeCOS keeps objects in memory and answers the object requests the adapter sends.
type fakeCOS struct {
	mu       sync.Mutex
	objects  map[string]*fakeObject
	requests []string
	prefixes []string
}

func xmlError(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	fmt.Fprintf(w, "<Error><Code>%s</Code><Message>%s</Message></Error>", code, code)
}

func (f *fakeCOS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	key := strings.TrimPrefix(r.URL.Path, "/")
	f.requests = append(f.requests, r.Method+" "+key)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		xmlError(w, http.StatusBadRequest, "IncompleteBody")
		return
	}

	switch {
	case r.Method == http.MethodGet && key == "":
		f.prefixes = append(f.prefixes, r.URL.Query().Get("prefix"))
		fmt.Fprint(w, "<ListBucketResult><IsTruncated>false</IsTruncated></ListBucketResult>")
	case r.Method == http.MethodPut && r.Header.Get("x-cos-copy-source") != "":
		source := r.Header.Get("x-cos-copy-source")
		_, escaped, _ := strings.Cut(source, "/")
		src, err := url.PathUnescape(escaped)
		if err != nil {
			xmlError(w, http.StatusBadRequest, "InvalidArgument")
			return
		}
		o, ok := f.objects[src]
		if !ok {
			xmlError(w, http.StatusNotFound, "NoSuchKey")
			return
		}
		if o.appendable {
			xmlError(w, http.StatusBadRequest, "InvalidObjectState")
			return
		}
		f.objects[key] = &fakeObject{data: append([]byte(nil), o.data...), ctype: o.ctype}
		fmt.Fprint(w, `<CopyObjectResult><ETag>"copied"</ETag></CopyObjectResult>`)
	case r.Method == http.MethodPut:
		f.objects[key] = &fakeObject{data: body, ctype: r.Header.Get("Content-Type")}
		w.Header().Set("x-cos-hash-crc64ecma", strconv.FormatUint(crc64.Checksum(body, crc64.MakeTable(crc64.ECMA)), 10))
	case r.Method == http.MethodPost && r.URL.Query().Has("append"):
		position, _ := strconv.Atoi(r.URL.Query().Get("position"))
		o, ok := f.objects[key]
		switch {
		case ok && !o.appendable:
			xmlError(w, http.StatusConflict, "ObjectNotAppendable")
			return
		case !ok && position != 0, ok && position != len(o.data):
			xmlError(w, http.StatusConflict, "PositionNotEqualToLength")
			return
		case !ok:
			o = &fakeObject{ctype: r.Header.Get("Content-Type"), appendable: true}
			f.objects[key] = o
		}
		o.data = append(o.data, body...)
		sum := md5.Sum(body)
		w.Header().Set("x-cos-content-sha1", hex.EncodeToString(sum[:]))
		w.Header().Set("x-cos-next-append-position", strconv.Itoa(len(o.data)))
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		o, ok := f.objects[key]
		if !ok {
			xmlError(w, http.StatusNotFound, "NoSuchKey")
			return
		}
		if o.ctype != "" {
			w.Header().Set("Content-Type", o.ctype)
		}
		w.Header().Set("ETag", `"etag"`)
		http.ServeContent(w, r, key, time.Unix(1700000000, 0), bytes.NewReader(o.data))
	case r.Method == http.MethodDelete:
		delete(f.objects, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		xmlError(w, http.StatusMethodNotAllowed, "MethodNotAllowed")
	}
}

func (f *fakeCOS) object(key string) (*fakeObject, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.objects[key]
	return o, ok
}

func (f *fakeCOS) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.requests...)
}

func newFakeStorage(t *testing.T, workDir string) (*Storage, *fakeCOS) {
	t.Helper()
	fake := &fakeCOS{objects: map[string]*fakeObject{}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)

	store, err := NewStorager(
		ps.WithCredential("hmac:id:key"),
		ps.WithName("bucket-1250000000"),
		ps.WithLocation("ap-test"),
		ps.WithWorkDir(workDir),
		ps.WithEnableVirtualDir(),
	)
	if err != nil {
		t.Fatal(err)
	}
	st := store.(*Storage)
	u, _ := url.Parse(srv.URL)
	c := cos.NewClient(&cos.BaseURL{BucketURL: u}, srv.Client())
	st.bucket = c.Bucket
	st.object = c.Object
	return st, fake
}

func TestSharedSuites(t *testing.T) {
	st, _ := newFakeStorage(t, "/suite/")
	tests.TestAppender(t, st)
	tests.TestCopier(t, st)
	tests.TestCopierWithVirtualDir(t, st)
}

func TestAppendCopyFeatures(t *testing.T) {
	st, _ := newFakeStorage(t, "/")
	f := st.Features()
	if !f.Copy || !f.CreateAppend || !f.WriteAppend || !f.CommitAppend {
		t.Fatalf("features = %+v", f)
	}
	meta := st.Metadata()
	if v, _ := meta.GetAppendSizeMaximum(); v != 5<<30 {
		t.Fatalf("append size maximum = %d", v)
	}
	if v, _ := meta.GetAppendTotalSizeMaximum(); v != 5<<30 {
		t.Fatalf("append total size maximum = %d", v)
	}
	st.workDir = "/work/"
	for in, want := range map[string]string{"a": "work/a", "/a": "a", "": "work/"} {
		if got := st.getAbsPath(in); got != want {
			t.Errorf("getAbsPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCopyRequest(t *testing.T) {
	st, fake := newFakeStorage(t, "/work/")
	src := "dir/a b+c%.txt"
	if _, err := st.Write(src, strings.NewReader("data"), 4, ps.WithContentType("text/plain")); err != nil {
		t.Fatal(err)
	}
	if err := st.Copy(src, "copy"); err != nil {
		t.Fatal(err)
	}
	o, ok := fake.object("work/copy")
	if !ok || string(o.data) != "data" || o.ctype != "text/plain" {
		t.Fatalf("copied object = %+v, %v", o, ok)
	}
	if err := st.Copy("/work/"+src, "/root-copy"); err != nil {
		t.Fatal(err)
	}
	if _, ok := fake.object("root-copy"); !ok {
		t.Fatal("absolute destination was not used")
	}

	err := st.Copy("missing", "copy")
	if !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("missing source error = %v", err)
	}

	before := len(fake.sent())
	err = st.Copy("a?b", "copy")
	if !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatalf("source with '?' error = %v", err)
	}
	if len(fake.sent()) != before {
		t.Fatal("source with '?' sent a request")
	}
}

func TestAppendRequests(t *testing.T) {
	st, fake := newFakeStorage(t, "/")

	if _, err := st.Write("k", strings.NewReader("old"), 3); err != nil {
		t.Fatal(err)
	}
	o, err := st.CreateAppend("k", ps.WithContentType("text/csv"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := fake.object("k"); ok {
		t.Fatal("CreateAppend kept the existing normal object")
	}

	if n, err := st.WriteAppend(o, strings.NewReader("ab"), 2); err != nil || n != 2 {
		t.Fatalf("first append = %d, %v", n, err)
	}
	if n, err := st.WriteAppend(o, nil, 0); err != nil || n != 0 {
		t.Fatalf("empty append = %d, %v", n, err)
	}
	if n, err := st.WriteAppend(o, strings.NewReader("cdXX"), 2); err != nil || n != 2 {
		t.Fatalf("second append = %d, %v", n, err)
	}
	if off := o.MustGetAppendOffset(); off != 4 {
		t.Fatalf("offset = %d", off)
	}

	// A short reader must fail without moving the offset.
	if _, err := st.WriteAppend(o, strings.NewReader("e"), 3); err == nil {
		t.Fatal("short reader succeeded")
	}
	if off := o.MustGetAppendOffset(); off != 4 {
		t.Fatalf("offset after short reader = %d", off)
	}

	// Another writer moved the object: COS rejects the stale position.
	o.SetAppendOffset(1)
	if _, err := st.WriteAppend(o, strings.NewReader("z"), 1); err == nil {
		t.Fatal("stale position succeeded")
	}
	if off := o.MustGetAppendOffset(); off != 1 {
		t.Fatalf("offset after stale position = %d", off)
	}
	o.SetAppendOffset(4)

	if err := st.CommitAppend(o); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := st.Read("k", &buf); err != nil || buf.String() != "abcd" {
		t.Fatalf("read = %q, %v", buf.String(), err)
	}
	got, _ := fake.object("k")
	if got.ctype != "text/csv" || !got.appendable {
		t.Fatalf("object = %+v", got)
	}

	before := len(fake.sent())
	for _, size := range []int64{-1, 5<<30 - 3} {
		if _, err := st.WriteAppend(o, strings.NewReader("x"), size); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Fatalf("size %d error = %v", size, err)
		}
	}
	if len(fake.sent()) != before {
		t.Fatal("invalid sizes sent a request")
	}
}

func TestEmptyAppendCommit(t *testing.T) {
	st, fake := newFakeStorage(t, "/")
	o, err := st.CreateAppend("empty", ps.WithContentType("text/plain"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.WriteAppend(o, bytes.NewReader(nil), 0); err != nil {
		t.Fatal(err)
	}
	if err := st.CommitAppend(o); err != nil {
		t.Fatal(err)
	}
	got, ok := fake.object("empty")
	if !ok || len(got.data) != 0 || got.ctype != "text/plain" {
		t.Fatalf("object = %+v, %v", got, ok)
	}
}

func TestListDirPrefix(t *testing.T) {
	for workDir, want := range map[string]string{"/": "", "/work/": "work/"} {
		st, fake := newFakeStorage(t, workDir)
		it, err := st.List("", ps.WithListMode(types.ListModeDir))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
			t.Fatalf("next = %v", err)
		}
		if len(fake.prefixes) != 1 || fake.prefixes[0] != want {
			t.Fatalf("work dir %q sent prefixes %q, want %q", workDir, fake.prefixes, want)
		}
	}
}

func TestResumeListings(t *testing.T) {
	s, _ := newFakeStorage(t, "/work/")
	multipart := tests.MultipartListingHandler(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("uploads") || q.Has("uploadId") {
			multipart(w, r)
			return
		}
		if q.Get("prefix") != "work/sub/" {
			t.Errorf("prefix: %v", q)
		}
		switch q.Get("marker") {
		case "":
			fmt.Fprint(w, `<ListBucketResult><IsTruncated>true</IsTruncated><NextMarker>a+&amp;%</NextMarker><Contents><Key>work/sub/a</Key></Contents><Contents><Key>work/sub/b</Key></Contents></ListBucketResult>`)
		case "a+&%":
			fmt.Fprint(w, `<ListBucketResult><Contents><Key>work/sub/c</Key></Contents></ListBucketResult>`)
		case "stuck":
			fmt.Fprint(w, `<ListBucketResult><IsTruncated>true</IsTruncated><NextMarker>stuck</NextMarker></ListBucketResult>`)
		default:
			t.Errorf("unexpected marker: %v", q)
		}
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	c := cos.NewClient(&cos.BaseURL{BucketURL: u}, server.Client())
	s.bucket, s.object = c.Bucket, c.Object
	for _, mode := range []types.ListMode{types.ListModePrefix, types.ListModeDir} {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			tests.TestResumeObjectPage(t, s, "sub/", mode, [3]string{"sub/a", "sub/b", "sub/c"})
		})
	}
	t.Run("uploads", func(t *testing.T) { tests.TestResumeUploadPage(t, s, "file", "a+/=", "b") })
	t.Run("parts", func(t *testing.T) { tests.TestResumePartPage(t, s, s.Create("file", ps.WithMultipartID("b")), 2, 8) })
	it, err := s.List("sub/", ps.WithContinuationToken("stuck"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = it.Next(); !errors.Is(err, io.ErrNoProgress) {
		t.Fatal(err)
	}
}
