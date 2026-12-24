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
package kodo

import (
	"bytes"
	"encoding/base64"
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

	"github.com/google/uuid"
	qs "github.com/qiniu/go-sdk/v7/storage"
	"github.com/qiniu/go-sdk/v7/storagev2/apis"
	qhttp "github.com/qiniu/go-sdk/v7/storagev2/http_client"
	"github.com/qiniu/go-sdk/v7/storagev2/region"
	"github.com/qiniu/go-sdk/v7/storagev2/uplog"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func kodoFixture(t *testing.T) *Storage {
	t.Helper()
	var mu sync.Mutex
	pending := map[string]map[int][]byte{}
	objects := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/list" {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Reqid", "test")
			switch r.URL.Query().Get("marker") {
			case "":
				fmt.Fprint(w, `{"marker":"a+b","items":[{"key":"work/sub/a","lastModified":"2020-01-01T00:00:00Z"},{"key":"work/sub/b","lastModified":"2020-01-01T00:00:00Z"}]}`)
			case "a+b":
				fmt.Fprint(w, `{"items":[{"key":"work/sub/c","lastModified":"2020-01-01T00:00:00Z"}]}`)
			default:
				t.Errorf("unexpected marker: %v", r.URL)
			}
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Reqid", "test")
		out := json.NewEncoder(w)
		if r.Method == "POST" && strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			file, head, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				return
			}
			b, err := io.ReadAll(file)
			if err != nil || r.FormValue("token") == "" || head.Header.Get("Content-Type") != "text/plain" {
				t.Errorf("bad form upload %v %v", head.Header, err)
			}
			objects[r.FormValue("key")] = b
			fmt.Fprint(w, `{"hash":"form"}`)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/buckets/bucket/objects/") {
			// BucketManager's stat and delete operations use the v1 management API.
			if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/work/") {
				b, ok := objects[strings.TrimPrefix(r.URL.Path, "/")]
				if !ok {
					w.WriteHeader(404)
					return
				}
				w.Write(b)
				return
			}
			op, encoded, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
			entry, err := base64.URLEncoding.DecodeString(encoded)
			key, valid := strings.CutPrefix(string(entry), "bucket:")
			if err != nil || !valid {
				t.Errorf("invalid management key %s", r.URL.Path)
			}
			obj, ok := objects[key]
			if !ok {
				w.WriteHeader(612)
				fmt.Fprint(w, `{"error":"no such file"}`)
				return
			}
			switch op {
			case "stat":
				fmt.Fprintf(w, `{"fsize":%d}`, len(obj))
			case "delete":
				delete(objects, key)
				fmt.Fprint(w, "{}")
			default:
				t.Errorf("unexpected %s %s", r.Method, r.URL)
				w.WriteHeader(400)
			}
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "UpToken ") {
			t.Error("missing token")
		}
		segments := strings.Split(strings.TrimPrefix(r.URL.Path, "/buckets/bucket/objects/"), "/")
		name, err := base64.URLEncoding.DecodeString(segments[0])
		if err != nil || !strings.HasPrefix(string(name), "work/") || segments[1] != "uploads" {
			t.Errorf("bad path %s", r.URL)
		}
		if len(segments) == 2 && r.Method == "POST" {
			id := uuid.NewString()
			pending[id] = map[int][]byte{}
			fmt.Fprintf(w, `{"uploadId":%q,"expireAt":4102444800}`, id)
			return
		}
		id := segments[2]
		parts, ok := pending[id]
		if !ok {
			w.WriteHeader(612)
			fmt.Fprint(w, `{"error":"no such uploadId"}`)
			return
		}
		switch r.Method {
		case "PUT":
			n, _ := strconv.Atoi(segments[3])
			b, err := io.ReadAll(r.Body)
			if err != nil || n < 1 || n > 10000 || int64(len(b)) != r.ContentLength {
				t.Errorf("part %d, length %d, actual %d, %v", n, r.ContentLength, len(b), err)
			}
			if string(b) == "abc" && r.Header.Get("Content-MD5") != "900150983cd24fb0d6963f7d28e17f72" {
				t.Error("wrong MD5")
			}
			parts[n] = b
			fmt.Fprintf(w, `{"etag":"p%d"}`, n)
		case "GET":
			marker, _ := strconv.Atoi(r.URL.Query().Get("part-number-marker"))
			var indexes []int
			for n := range parts {
				if n > marker {
					indexes = append(indexes, n)
				}
			}
			sort.Ints(indexes)
			res := map[string]any{"uploadId": id, "expireAt": 4102444800}
			if len(indexes) > 0 {
				n := indexes[0]
				res["parts"] = []any{map[string]any{"partNumber": n, "etag": fmt.Sprintf("p%d", n), "size": len(parts[n])}}
				if len(indexes) > 1 {
					res["partNumberMarker"] = n
				}
			}
			out.Encode(res)
		case "DELETE":
			delete(pending, id)
			fmt.Fprint(w, "{}")
		case "POST":
			var args struct {
				Parts []struct {
					PartNumber int
					Etag       string
				}
				MimeType string
			}
			if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
				t.Error(err)
			}
			if string(name) == "work/x" && args.MimeType != "text/plain" {
				t.Error("lost content type")
			}
			var b []byte
			for _, p := range args.Parts {
				if p.Etag != fmt.Sprintf("p%d", p.PartNumber) {
					w.WriteHeader(400)
					fmt.Fprint(w, `{"error":"wrong etag"}`)
					return
				}
				b = append(b, parts[p.PartNumber]...)
			}
			objects[string(name)] = b
			if string(name) == "work/x" && !bytes.HasSuffix(b, []byte("abc")) {
				t.Error("wrong part order")
			}
			delete(pending, id)
			fmt.Fprint(w, `{"hash":"final"}`)
		}
	}))
	t.Cleanup(server.Close)
	store, err := NewStorager(pairs.WithName("bucket"), pairs.WithWorkDir("/work/"), pairs.WithEndpoint("https:example.org"), pairs.WithCredential("hmac:fake:test"))
	if err != nil {
		t.Fatal(err)
	}
	s := store.(*Storage)
	s.domain = server.URL
	uplog.DisableUplog()
	t.Cleanup(uplog.EnableUplog)
	s.bucket = qs.NewBucketManagerEx(s.bucket.Mac, &qs.Config{Region: &qs.Region{RsHost: server.URL, RsfHost: server.URL, SrcUpHosts: []string{server.URL}}}, s.bucket.Client)
	s.multipartAPI = apis.NewStorage(&qhttp.Options{
		BasicHTTPClient: uploadClient{server.Client()}, UseInsecureProtocol: true,
		Regions: &region.Region{Up: region.Endpoints{Preferred: []string{server.URL}}},
	})
	return s
}

func TestMultipartKodo(t *testing.T) {
	s := kodoFixture(t)
	tests.TestMultiparter(t, s)
}

func TestListAndResume(t *testing.T) {
	s := kodoFixture(t)
	o, err := s.CreateMultipart("x")
	if err != nil {
		t.Fatal(err)
	}
	id := o.MustGetMultipartID()
	if _, _, err = s.WriteMultipart(o, strings.NewReader("a"), 3, 0); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	b := bytes.Repeat([]byte("b"), minPartSize)
	_, first, err := s.WriteMultipart(o, bytes.NewReader(b), int64(len(b)), 0)
	if err != nil {
		t.Fatal(err)
	}
	var cb bytes.Buffer
	_, last, err := s.WriteMultipart(o, strings.NewReader("abc!"), 3, 7, pairs.WithContentMd5("kAFQmDzST7DWlj99KOF/cg=="), pairs.WithIoCallback(func(b []byte) { cb.Write(b) }))
	if err != nil || cb.String() != "abc" {
		t.Fatal(err, cb.String())
	}
	s.pending.Clear()
	o, err = s.Stat("/work/x", pairs.WithMultipartID(id))
	if err != nil {
		t.Fatal(err)
	}
	it, err := s.ListMultipart(o)
	if err != nil {
		t.Fatal(err)
	}
	tests.TestResumePartPage(t, s, o, 0, 7)
	for _, want := range []*types.Part{first, last} {
		p, err := it.Next()
		if err != nil || *p != *want {
			t.Fatalf("got %v, %v", p, err)
		}
	}
	if err = s.CompleteMultipart(o, []*types.Part{last, first}, pairs.WithContentType("text/plain")); err != nil || !o.Mode.IsRead() {
		t.Fatal(err)
	}
	if _, err := s.Stat("x", pairs.WithMultipartID(id)); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatal(err)
	}
	if err = s.Delete("x", pairs.WithMultipartID(id)); err != nil {
		t.Fatal(err)
	}
}

func TestMultipartRoundTrip(t *testing.T) { tests.TestMultipartRoundTrip(t, kodoFixture(t)) }

func TestResumeObjects(t *testing.T) {
	s := kodoFixture(t)
	if _, err := s.List("", pairs.WithListMode(types.ListModePart), pairs.WithContinuationToken("unexpected")); !errors.Is(err, types.ErrInvalidContinuationToken) {
		t.Fatal(err)
	}
	for _, mode := range []types.ListMode{types.ListModeDir, types.ListModePrefix} {
		tests.TestResumeObjectPage(t, s, "sub/", mode, [3]string{"sub/a", "sub/b", "sub/c"})
	}
}

func TestWriteStat(t *testing.T) {
	s := kodoFixture(t)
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
