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
package uss

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

type ussFile struct {
	data []byte
	tag  string
}
type ussServer struct {
	files       map[string]ussFile
	assembled   []byte
	total, next int
	retryDelete bool
}

func (f *ussServer) storage(t *testing.T) *Storage {
	s := ussFixture(t, nil)
	s.workDir = "/work/"
	s.transport = responseFunc(func(r *http.Request) (*http.Response, error) {
		h := r.Header
		key := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/bucket/"), "/")
		res := &http.Response{StatusCode: 200, Header: make(http.Header), Request: r}
		file, ok := f.files[key]
		var data []byte
		switch {
		case r.Method == "PUT":
			var b []byte
			if r.Body != nil {
				defer r.Body.Close()
				var err error
				b, err = io.ReadAll(r.Body)
				if err != nil {
					return nil, err
				}
			}
			switch h.Get("X-Upyun-Multi-Stage") {
			case "":
				f.files[key] = ussFile{b, h.Get(tagHeader)}
			case "initiate":
				if h.Get("X-Upyun-Multi-Part-Size") != strconv.Itoa(minPartSize) || h.Get("X-Upyun-Multi-Disorder") != "true" || (key == "work/key" && h.Get("X-Upyun-Multi-Type") != "text/plain") {
					t.Errorf("invalid initiation %v", h)
				}
				f.total, _ = strconv.Atoi(h.Get("X-Upyun-Multi-Length"))
				f.assembled = nil
				f.next = 0
				res.Header.Set("X-Upyun-Multi-Uuid", "native")
			case "upload":
				if h.Get("X-Upyun-Multi-Uuid") != "native" || h.Get("X-Upyun-Part-Id") != strconv.Itoa(f.next) || r.ContentLength != int64(len(b)) {
					t.Errorf("invalid part %v, length %d", h, r.ContentLength)
				}
				f.next++
				f.assembled = append(f.assembled, b...)
			case "complete":
				if h.Get("X-Upyun-Multi-Uuid") != "native" || len(f.assembled) != f.total {
					t.Error("invalid completion")
				}
				f.files[key] = ussFile{data: f.assembled}
			default:
				t.Error("unknown stage")
			}
		case r.Method == "GET" && h.Get("X-Upyun-Folder") == "true":
			children := map[string]string{}
			for k := range f.files {
				child, found := strings.CutPrefix(k, key+"/")
				if !found {
					continue
				}
				name, _, dir := strings.Cut(child, "/")
				children[name] = "text/plain"
				if dir {
					children[name] = "folder"
				}
			}
			var names []string
			for k := range children {
				names = append(names, k)
			}
			sort.Strings(names)
			start, _ := strconv.Atoi(h.Get("X-List-Iter"))
			iter := "g2gCZAAEbmV4dGQAA2VvZg"
			var files []map[string]string
			if start < len(names) {
				name := names[start]
				files = append(files, map[string]string{"name": name, "type": children[name]})
				if start+1 < len(names) {
					iter = strconv.Itoa(start + 1)
				}
			}
			data, _ = json.Marshal(map[string]any{"files": files, "iter": iter})
		case r.Method == "DELETE" && h.Get("X-Upyun-Folder") == "true":
			for k := range f.files {
				if strings.HasPrefix(k, key+"/") {
					t.Error("deleting non-empty folder")
				}
			}
		case !ok:
			res.StatusCode = 404
			data = []byte(`{"code":40400001,"msg":"not found"}`)
		case r.Method == "HEAD":
			res.Header.Set("X-Upyun-File-Size", strconv.Itoa(len(file.data)))
			res.Header.Set(tagHeader, file.tag)
		case r.Method == "GET":
			data = file.data
		case r.Method == "DELETE":
			if f.retryDelete {
				f.retryDelete = false
				res.StatusCode = 429
				data = []byte(`{"code":42900007,"msg":"concurrent put or delete"}`)
			} else {
				delete(f.files, key)
			}
		default:
			t.Errorf("unexpected %s %s", r.Method, key)
		}
		res.ContentLength = int64(len(data))
		res.Body = io.NopCloser(bytes.NewReader(data))
		return res, nil
	})
	return s
}

func TestMultipartUSS(t *testing.T) {
	f := ussServer{files: map[string]ussFile{}}
	tests.TestMultiparter(t, f.storage(t))
	if len(f.files) != 0 {
		t.Error("leftover files")
	}
}

func TestStagedUploads(t *testing.T) {
	f := ussServer{files: map[string]ussFile{"work/key": {data: []byte("old")}}, retryDelete: true}
	s := f.storage(t)
	if _, err := s.CreateMultipart("../key"); err == nil {
		t.Fatal("invalid key accepted")
	}
	a, err := s.CreateMultipart("key")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateMultipart("key", pairs.WithContentType("text/plain"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = s.Delete("key", pairs.WithMultipartID(a.MustGetMultipartID())); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err = s.WriteMultipart(b, strings.NewReader("a"), 3, 0); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	_, stale, err := s.WriteMultipart(b, strings.NewReader("xyz"), 3, 7)
	if err != nil {
		t.Fatal(err)
	}
	_, last, err := s.WriteMultipart(b, strings.NewReader("abc"), 3, 7, pairs.WithContentMd5("kAFQmDzST7DWlj99KOF/cg=="))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CompleteMultipart(b, []*types.Part{stale}); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	buf := bytes.Repeat([]byte("b"), minPartSize)
	_, first, err := s.WriteMultipart(b, bytes.NewReader(buf), minPartSize, 2)
	if err != nil {
		t.Fatal(err)
	}
	s = f.storage(t)
	id := pairs.WithMultipartID(b.MustGetMultipartID())
	if _, err = s.Stat("other", id); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatal(err)
	}
	b, err = s.Stat("key", id)
	if err != nil {
		t.Fatal(err)
	}
	it, err := s.ListMultipart(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []*types.Part{first, last} {
		got, err := it.Next()
		if err != nil || *got != *want {
			t.Fatalf("part %v, %v", got, err)
		}
	}
	visible, err := s.List("", pairs.WithListMode(types.ListModeDir))
	if err != nil {
		t.Fatal(err)
	}
	if o, err := visible.Next(); err != nil || o.Path != "key" {
		t.Fatal(o, err)
	}
	if _, err = visible.Next(); err != types.IterateDone {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	parts := []*types.Part{last, first}
	if err = s.CompleteMultipartWithContext(ctx, b, parts); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if string(f.files["work/key"].data) != "old" || f.retryDelete {
		t.Fatal("incorrect abort or premature publication")
	}
	if err = s.CompleteMultipart(b, parts); err != nil {
		t.Fatal(err)
	}
	if !b.Mode.IsRead() || len(f.files) != 1 || !bytes.Equal(f.files["work/key"].data, append(buf, "abc"...)) || f.next != 2 {
		t.Fatal("wrong content or incomplete cleanup")
	}
}

func TestMultipartRoundTrip(t *testing.T) {
	f := ussServer{files: map[string]ussFile{}}
	tests.TestMultipartRoundTrip(t, f.storage(t))
}

func TestResumeStagedListings(t *testing.T) {
	f := ussServer{files: map[string]ussFile{}}
	s := f.storage(t)
	const first = "00000000-0000-0000-0000-000000000001"
	const other = "00000000-0000-0000-0000-000000000002"
	const last = "00000000-0000-0000-0000-000000000003"
	for id, key := range map[string]string{first: "key", other: "unrelated", last: "key"} {
		data, err := json.Marshal(uploadManifest{Key: s.getAbsPath(key)})
		if err != nil {
			t.Fatal(err)
		}
		f.files[s.uploadPath(id)+"/session"] = ussFile{data: data}
	}
	t.Run("uploads", func(t *testing.T) { tests.TestResumeUploadPage(t, s, "key", first, last) })
	o, err := s.Stat("key", pairs.WithMultipartID(last))
	if err != nil {
		t.Fatal(err)
	}
	for _, idx := range []int{2, 7} {
		f.files[s.uploadPath(last)+"/"+partName(idx)] = ussFile{data: []byte("abc"), tag: "tag"}
	}
	it, err := s.ListMultipart(o)
	if err != nil {
		t.Fatal(err)
	}
	// The session manifest follows the last part in its own, filtered page.
	for _, idx := range []int{2, 7} {
		p, err := it.Next()
		if err != nil || p.Index != idx || it.ContinuationToken() == "" {
			t.Fatalf("part %d: %v, %v", idx, p, err)
		}
		it, err = s.ListMultipart(o, pairs.WithContinuationToken(it.ContinuationToken()))
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err = it.Next(); !errors.Is(err, types.IterateDone) || it.ContinuationToken() != "" {
		t.Fatal(err)
	}
}
