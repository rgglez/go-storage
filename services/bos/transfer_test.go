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
package bos

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

type upload struct {
	Key   string `json:"key"`
	ID    string `json:"uploadId"`
	parts map[int][]byte
}

func bosFixture(t *testing.T) *Storage {
	t.Helper()
	var mu sync.Mutex
	objects := map[string][]byte{}
	pending := map[string]upload{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("prefix") == "work/sub/" {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Reqid", "test")
			switch r.URL.Query().Get("marker") {
			case "":
				fmt.Fprint(w, `{"nextMarker":"a+b","isTruncated":true,"contents":[{"key":"work/sub/a","lastModified":"2020-01-01T00:00:00Z"},{"key":"work/sub/b","lastModified":"2020-01-01T00:00:00Z"}]}`)
			case "a+b":
				fmt.Fprint(w, `{"contents":[{"key":"work/sub/c","lastModified":"2020-01-01T00:00:00Z"}]}`)
			default:
				t.Errorf("unexpected marker: %v", r.URL)
			}
			return
		}
		mu.Lock()
		defer mu.Unlock()
		key := strings.TrimPrefix(r.URL.Path, "/bucket/")
		if r.Header.Get("Authorization") == "" || !strings.HasPrefix(r.URL.Path, "/bucket") {
			t.Errorf("bad BOS request %v", r.URL)
		}
		q := r.URL.Query()
		id := q.Get("uploadId")
		u, ok := pending[id]
		out := json.NewEncoder(w)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		fail := func(status int, code string) {
			w.WriteHeader(status)
			out.Encode(map[string]string{"code": code, "message": code})
		}
		switch {
		case q.Has("uploads") && r.Method == "POST":
			u = upload{key, uuid.NewString(), map[int][]byte{}}
			pending[u.ID] = u
			out.Encode(u)
		case q.Has("uploads") && r.Method == "GET":
			var uploads []upload
			for _, v := range pending {
				if strings.HasPrefix(v.Key, q.Get("prefix")) {
					uploads = append(uploads, v)
				}
			}
			out.Encode(map[string]any{"uploads": uploads})
		case id != "" && (!ok || u.Key != key):
			fail(404, "NoSuchUpload")
		case id != "" && r.Method == "DELETE":
			delete(pending, id)
			w.WriteHeader(204)
		case id != "" && r.Method == "PUT":
			n, _ := strconv.Atoi(q.Get("partNumber"))
			if n < 1 || n > 10000 {
				t.Error("invalid part number")
			}
			u.parts[n] = body
			w.Header().Set("ETag", fmt.Sprintf("\"part%d\"", n))
		case id != "" && r.Method == "GET":
			marker, _ := strconv.Atoi(q.Get("partNumberMarker"))
			var numbers []int
			for n := range u.parts {
				if n > marker {
					numbers = append(numbers, n)
				}
			}
			sort.Ints(numbers)
			res := map[string]any{"uploadId": id}
			if len(numbers) > 0 {
				n := numbers[0]
				res["parts"] = []any{map[string]any{"partNumber": n, "size": len(u.parts[n]), "eTag": fmt.Sprintf("part%d", n)}}
				res["isTruncated"] = len(numbers) > 1
				res["nextPartNumberMarker"] = n
			}
			out.Encode(res)
		case id != "" && r.Method == "POST":
			var args struct {
				Parts []struct {
					PartNumber int
					ETag       string
				}
			}
			if err := json.Unmarshal(body, &args); err != nil {
				t.Error(err)
			}
			var data []byte
			for _, p := range args.Parts {
				if p.ETag != fmt.Sprintf("part%d", p.PartNumber) {
					fail(400, "InvalidPart")
					return
				}
				data = append(data, u.parts[p.PartNumber]...)
			}
			objects[key] = data
			delete(pending, id)
			fmt.Fprint(w, `{"eTag":"final"}`)
		case q.Has("append") && r.Method == "POST":
			if !q.Has("offset") {
				if len(body) != 0 {
					t.Error("missing append offset")
				}
				objects[key] = nil
			} else if q.Get("offset") != strconv.Itoa(len(objects[key])) {
				fail(409, "OffsetIncorrect")
				return
			}
			objects[key] = append(objects[key], body...)
			w.Header().Set("x-bce-next-append-offset", strconv.Itoa(len(objects[key])))
		case r.Method == "PUT":
			if r.Header.Get("Content-Type") != "text/plain" {
				t.Error("lost content type")
			}
			objects[key] = body
			w.Header().Set("ETag", "\"object\"")
		case r.Method == "DELETE":
			delete(objects, key)
			w.WriteHeader(204)
		case r.Method == "HEAD" || r.Method == "GET":
			data, ok := objects[key]
			if !ok {
				fail(404, "NoSuchKey")
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
			if r.Method == "GET" {
				w.Write(data)
			}
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			fail(400, "BadRequest")
		}
	}))
	t.Cleanup(server.Close)
	store, err := NewStorager(pairs.WithEndpoint("http:"+strings.TrimPrefix(server.URL, "http://")), pairs.WithName("bucket"), pairs.WithCredential("hmac:fake:test"), pairs.WithWorkDir("/work/"))
	if err != nil {
		t.Fatal(err)
	}
	return store.(*Storage)
}

func TestMultiparter(t *testing.T) { tests.TestMultiparter(t, bosFixture(t)) }
func TestAppender(t *testing.T)    { tests.TestAppender(t, bosFixture(t)) }

func TestAppendOffsets(t *testing.T) {
	s := bosFixture(t)
	o, err := s.CreateAppend("key")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.WriteAppend(o, strings.NewReader("ab"), 2); err != nil {
		t.Fatal(err)
	}
	o.SetAppendOffset(0)
	if _, err = s.WriteAppend(o, strings.NewReader("cd"), 2); err == nil || o.MustGetAppendOffset() != 0 {
		t.Fatal("stale offset accepted")
	}
	o.SetAppendOffset(2)
	if _, err = s.WriteAppend(o, strings.NewReader("c"), 2); !errors.Is(err, io.ErrUnexpectedEOF) || o.MustGetAppendOffset() != 2 {
		t.Fatal(err)
	}
	if err = s.CommitAppend(o); err != nil || !o.Mode.IsRead() {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err = s.Read("/work/key", &buf); err != nil || buf.String() != "ab" {
		t.Fatal(buf.String(), err)
	}
}

func TestPartSelection(t *testing.T) {
	s := bosFixture(t)
	o, err := s.CreateMultipart("x")
	if err != nil {
		t.Fatal(err)
	}
	id := o.MustGetMultipartID()
	a := bytes.Repeat([]byte("a"), minPartSize)
	_, first, err := s.WriteMultipart(o, bytes.NewReader(a), int64(len(a)), 0)
	if err != nil {
		t.Fatal(err)
	}
	_, last, err := s.WriteMultipart(o, strings.NewReader("b"), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	it, err := s.ListMultipart(s.Create("x", pairs.WithMultipartID(id)))
	if err != nil {
		t.Fatal(err)
	}
	tests.TestResumePartPage(t, s, o, 0, 1)
	for _, expected := range []*types.Part{first, last} {
		p, err := it.Next()
		if err != nil || *p != *expected {
			t.Fatalf("got %v, %v", p, err)
		}
	}
	if err = s.CompleteMultipart(o, []*types.Part{first, first}); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	bad := *last
	bad.ETag = "invalid"
	if err = s.CompleteMultipart(o, []*types.Part{&bad}); err == nil || !o.Mode.IsPart() {
		t.Fatal("unexpected completion")
	}
	if err = s.CompleteMultipart(o, []*types.Part{last, first}); err != nil || !o.Mode.IsRead() {
		t.Fatal(err)
	}
	if err = s.Delete("x", pairs.WithMultipartID(id)); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err = s.Read("x", &buf); err != nil || !bytes.Equal(buf.Bytes(), append(a, 'b')) {
		t.Fatal("bad published content", err)
	}
}

func TestMultipartRoundTrip(t *testing.T) { tests.TestMultipartRoundTrip(t, bosFixture(t)) }

func TestConcurrentParts(t *testing.T) {
	s := bosFixture(t)
	o, err := s.CreateMultipart("parallel")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, part, err := s.WriteMultipart(o, strings.NewReader("abc"), 3, index, pairs.WithContentMd5("kAFQmDzST7DWlj99KOF/cg=="))
			if err != nil || part == nil || part.Index != index {
				t.Errorf("part %d: %v, %v", index, part, err)
			}
		}(i)
	}
	wg.Wait()
	if err := s.Delete("parallel", pairs.WithMultipartID(o.MustGetMultipartID())); err != nil {
		t.Fatal(err)
	}
}

func TestResumeObjects(t *testing.T) {
	s := bosFixture(t)
	if _, err := s.List("", pairs.WithListMode(types.ListModePart), pairs.WithContinuationToken("unexpected")); !errors.Is(err, types.ErrInvalidContinuationToken) {
		t.Fatal(err)
	}
	for _, mode := range []types.ListMode{types.ListModeDir, types.ListModePrefix} {
		tests.TestResumeObjectPage(t, s, "sub/", mode, [3]string{"sub/a", "sub/b", "sub/c"})
	}
}

func TestWriteStat(t *testing.T) {
	s := bosFixture(t)
	content := []byte("contents")
	for _, size := range []int{len(content), 3, 0} { // Overwrite with shorter data.
		n, err := s.Write("file", bytes.NewReader(content), int64(size), pairs.WithContentType("text/plain"))
		if err != nil || n != int64(size) {
			t.Fatal(n, err)
		}
		o, err := s.Stat("file")
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := o.GetContentLength(); !ok || got != int64(size) {
			t.Fatalf("stat size %d, want %d", got, size)
		}
		var buf bytes.Buffer
		if _, err := s.Read("file", &buf); err != nil || !bytes.Equal(buf.Bytes(), content[:size]) {
			t.Fatalf("read %q, %v", buf.Bytes(), err)
		}
	}
	if err := s.Delete("file"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Stat("file"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("stat after delete: %v", err)
	}
}
