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
package azfile

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func TestFeatures(t *testing.T) {
	opts := []types.Pair{pairs.WithCredential("hmac:audit:dGVzdA=="), pairs.WithEndpoint("http:127.0.0.1:1"), pairs.WithName("share")}
	srv, err := NewServicer(opts...)
	if err != nil || !srv.Features().Create {
		t.Fatal(err)
	}
	st, err := NewStorager(opts...)
	if err != nil || !st.Features().WriteAppend || st.Metadata().Name != "share" {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = srv.GetWithContext(ctx, "share"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err = srv.Delete("../other"); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) *Service {
	t.Helper()
	var mu sync.Mutex
	shares := map[string]bool{"share": true}
	dirs := map[string]bool{}
	files := map[string][]byte{}
	versions := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !strings.HasPrefix(r.Header.Get("Authorization"), "SharedKey audit:") {
			t.Error("missing signature")
		}
		key := strings.TrimPrefix(r.URL.Path, "/")
		q := r.URL.Query()
		fail := func(code int, msg string) {
			w.Header().Set("x-ms-error-code", msg)
			w.WriteHeader(code)
			if r.Method != "HEAD" {
				fmt.Fprintf(w, "<Error><Code>%s</Code><Message>fixture</Message></Error>", msg)
			}
		}
		switch {
		case q.Get("comp") == "list" && q.Get("restype") == "directory":
			if strings.TrimSuffix(key, "/") != "share/work/nested" {
				t.Errorf("unexpected directory %s", key)
			}
			prefix := q.Get("prefix")
			if prefix != "" && prefix != "file" {
				t.Errorf("unexpected prefix %q", prefix)
			}
			fmt.Fprint(w, "<EnumerationResults><Entries>")
			next := ""
			switch q.Get("marker") {
			case "":
				next = "next+/="
				if prefix == "" {
					fmt.Fprint(w, "<Directory><Name>child</Name></Directory>")
				} else {
					fmt.Fprint(w, "<File><Name>file1</Name><Properties><Content-Length>1</Content-Length></Properties></File>")
				}
				fmt.Fprint(w, "<File><Name>file2</Name><Properties><Content-Length>1</Content-Length></Properties></File>")
			case "next+/=":
				fmt.Fprint(w, "<File><Name>file3</Name></File>")
			default:
				t.Errorf("unexpected marker %v", q)
			}
			fmt.Fprintf(w, "</Entries><NextMarker>%s</NextMarker></EnumerationResults>", next)
			return
		case q.Get("comp") == "list":
			if key != "" || r.Method != "GET" {
				t.Errorf("unexpected list %v", r.URL)
			}
			fmt.Fprint(w, "<EnumerationResults><Shares>")
			marker := ""
			if q.Get("marker") == "" {
				marker = "page2"
				fmt.Fprint(w, "<Share><Name>share</Name></Share>")
			} else {
				if q.Get("marker") != "page2" {
					t.Error("bad marker")
				}
				for name := range shares {
					if name != "share" {
						fmt.Fprintf(w, "<Share><Name>%s</Name></Share>", name)
					}
				}
			}
			fmt.Fprintf(w, "</Shares><NextMarker>%s</NextMarker></EnumerationResults>", marker)
			return
		case q.Get("restype") == "share":
			if key == "forbidden" {
				fail(403, "AuthorizationFailure")
				return
			}
			switch r.Method {
			case "PUT":
				if shares[key] {
					fail(409, "ShareAlreadyExists")
					return
				}
				shares[key] = true
				w.WriteHeader(201)
			case "HEAD", "GET":
				if !shares[key] {
					fail(404, "ShareNotFound")
				}
			case "DELETE":
				if r.Header.Get("x-ms-delete-snapshots") != "" {
					t.Error("unexpected snapshot deletion")
				}
				if !shares[key] {
					fail(404, "ShareNotFound")
					return
				}
				delete(shares, key)
				w.WriteHeader(202)
			default:
				t.Error("unexpected share operation")
			}
			return
		case q.Get("restype") == "directory":
			if key != "share/work" && key != "share/work/nested" {
				t.Errorf("unexpected directory %s", key)
			}
			if r.Method == "PUT" {
				if dirs[key] {
					fail(409, "ResourceAlreadyExists")
					return
				}
				dirs[key] = true
				w.WriteHeader(201)
			} else if !dirs[key] {
				fail(404, "ResourceNotFound")
			}
			return
		}
		if !strings.HasPrefix(key, "share/work/") || !dirs["share/work"] {
			t.Errorf("invalid file %s", key)
		}
		data, ok := files[key]
		if !ok && r.Method != "PUT" {
			fail(404, "ResourceNotFound")
			return
		}
		tag := func() { w.Header().Set("ETag", fmt.Sprintf("\"v%d\"", versions[key])) }
		switch r.Method {
		case "HEAD":
			tag()
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		case "GET":
			tag()
			w.Write(data)
		case "DELETE":
			delete(files, key)
			w.WriteHeader(202)
		case "PUT":
			status := 201
			switch q.Get("comp") {
			case "":
				n, err := strconv.Atoi(r.Header.Get("x-ms-content-length"))
				// Appendable files start empty. Write creates the file with its final size.
				if err != nil || n != 0 && key != "share/work/file" {
					t.Error("non-empty creation")
				}
				files[key] = make([]byte, n)
			case "properties":
				n, err := strconv.Atoi(r.Header.Get("x-ms-content-length"))
				if !ok || err != nil || n < 0 || n > 16<<20 {
					t.Errorf("bad length %d", n)
					fail(400, "InvalidRange")
					return
				}
				files[key] = make([]byte, n)
				copy(files[key], data)
				status = 200
			case "range":
				body, err := io.ReadAll(r.Body)
				var offset, end int
				_, scanErr := fmt.Sscanf(r.Header.Get("x-ms-range"), "bytes=%d-%d", &offset, &end)
				if err != nil || scanErr != nil || offset < 0 || end >= len(data) || end-offset+1 != len(body) || r.Header.Get("x-ms-write") != "update" {
					t.Errorf("bad range %v, %v", err, scanErr)
					fail(400, "InvalidRange")
					return
				}
				if len(body) > 4<<20 {
					fail(413, "RequestBodyTooLarge")
					return
				}
				sum := md5.Sum(body)
				if v := r.Header.Get("Content-MD5"); v != "" && v != base64.StdEncoding.EncodeToString(sum[:]) {
					fail(400, "Md5Mismatch")
					return
				}
				if string(body) == "abc" && r.Header.Get("Content-MD5") != "kAFQmDzST7DWlj99KOF/cg==" {
					t.Error("missing transactional MD5")
				}
				if string(body) == "reject" {
					fail(400, "InvalidRange")
					return
				}
				if string(body) == "changed" {
					versions[key]++
					files[key] = []byte("replacement")
					fail(400, "InvalidRange")
					return
				}
				copy(data[offset:], body)
			default:
				t.Error("unknown PUT")
			}
			versions[key]++
			tag()
			w.WriteHeader(status)
		default:
			t.Errorf("unexpected %s %s", r.Method, key)
		}
	}))
	t.Cleanup(server.Close)
	srv, err := NewServicer(pairs.WithCredential("hmac:audit:dGVzdA=="), pairs.WithEndpoint(server.URL), pairs.WithWorkDir("/work/"))
	if err != nil {
		t.Fatal(err)
	}
	return srv.(*Service)
}

func TestService(t *testing.T) {
	s := fixture(t)
	tests.TestServicer(t, s)
	if _, err := s.Get("forbidden"); !errors.Is(err, services.ErrPermissionDenied) {
		t.Fatal(err)
	}
	if _, err := s.Create("share"); err == nil {
		t.Fatal("duplicate share accepted")
	}
}

func TestAppender(t *testing.T) {
	s, err := fixture(t).Get("share")
	if err != nil {
		t.Fatal(err)
	}
	tests.TestAppender(t, s)
}

func TestAppendRecovery(t *testing.T) {
	s, err := fixture(t).Get("share")
	if err != nil {
		t.Fatal(err)
	}
	const key = "nested/key"
	start := func() *types.Object {
		o, err := s.CreateAppend(key)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	stale := start()
	o := start()
	if _, err = s.WriteAppend(stale, strings.NewReader("x"), 1); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if _, err = s.WriteAppend(o, strings.NewReader("x"), 2); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if _, err = s.WriteAppend(o, strings.NewReader("x"), (4<<20)+1); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if _, err = s.WriteAppend(o, nil, 0); err != nil {
		t.Fatal(err)
	}
	var cb strings.Builder
	if _, err = s.WriteAppend(o, strings.NewReader("abc!"), 3, pairs.WithContentMd5("kAFQmDzST7DWlj99KOF/cg=="), pairs.WithIoCallback(func(b []byte) { cb.Write(b) })); err != nil || cb.String() != "abc" {
		t.Fatal(err)
	}
	if _, err = s.WriteAppend(o, strings.NewReader("reject"), 6); err == nil || o.MustGetAppendOffset() != 3 {
		t.Fatal("lost failure or advanced offset")
	}
	if _, err = s.WriteAppend(o, strings.NewReader("!"), 1); err != nil {
		t.Fatal(err)
	}
	if err = s.CommitAppend(o); err != nil || !o.Mode.IsRead() {
		t.Fatal(err)
	}
	var out strings.Builder
	if _, err = s.Read(key, &out); err != nil || out.String() != "abc!" {
		t.Fatal(err, out.String())
	}
	o = start()
	if _, err = s.WriteAppend(o, strings.NewReader("changed"), 7); err == nil {
		t.Fatal("lost conflict")
	}
	if err = s.CommitAppend(o); err == nil {
		t.Fatal("committed another version")
	}
	out.Reset()
	if _, err = s.Read(key, &out); err != nil || out.String() != "replacement" {
		t.Fatal("rollback overwrote another writer", err)
	}
}

func TestExistingWorkDir(t *testing.T) {
	srv := fixture(t)
	for i := 0; i < 2; i++ {
		f := srv.f
		f.Name = "share"
		st, err := f.NewStorager()
		if err != nil || st.Metadata().WorkDir != "/work/" {
			t.Fatal(st, err)
		}
		o, err := st.CreateAppend("/work/empty")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err = st.WriteAppendWithContext(ctx, o, strings.NewReader("x"), 1); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if _, err = st.WriteAppend(o, strings.NewReader("x"), 1, pairs.WithContentMd5("bad")); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Fatal(err)
		}
		if err = st.CommitAppend(o); err != nil || o.MustGetAppendOffset() != 0 {
			t.Fatal(err)
		}
		if _, err = st.WriteAppend(o, strings.NewReader("x"), 1); !errors.Is(err, services.ErrObjectModeInvalid) {
			t.Fatal(err)
		}
	}
}

func TestResumeShares(t *testing.T) {
	s := fixture(t)
	if _, err := s.Create("second"); err != nil {
		t.Fatal(err)
	}
	it, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	share, err := it.Next()
	if err != nil || share.Metadata().Name != "share" || it.ContinuationToken() != "page2" {
		t.Fatalf("first share: %v, %v", share, err)
	}
	it, err = s.List(pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	share, err = it.Next()
	if err != nil || share.Metadata().Name != "second" || it.ContinuationToken() != "" {
		t.Fatalf("second share: %v, %v", share, err)
	}
	if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal(err)
	}
}

func TestResumeFiles(t *testing.T) {
	s := fixture(t).storageFor("share")
	t.Run("default", func(t *testing.T) {
		it, err := s.List("nested")
		if err != nil {
			t.Fatal(err)
		}
		o, err := it.Next()
		if err != nil || !o.Mode.IsDir() || o.Path != "nested/child/" || o.ID != "work/nested/child/" {
			t.Fatalf("directory entry: %v, %v", o, err)
		}
	})
	t.Run("dir", func(t *testing.T) {
		tests.TestResumeObjectPage(t, s, "nested", types.ListModeDir, [3]string{"nested/child/", "nested/file2", "nested/file3"})
	})
	t.Run("prefix", func(t *testing.T) {
		tests.TestResumeObjectPage(t, s, "nested/file", types.ListModePrefix, [3]string{"nested/file1", "nested/file2", "nested/file3"})
	})
}

func TestWriteStat(t *testing.T) {
	s, err := fixture(t).Get("share")
	if err != nil {
		t.Fatal(err)
	}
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

func TestWriteRanges(t *testing.T) {
	s, err := fixture(t).Get("share")
	if err != nil {
		t.Fatal(err)
	}
	const limit = 4 << 20
	content := make([]byte, 2*limit+1)
	for i := range content {
		content[i] = byte(i % 251) // Not a divisor of the range size, so swapped ranges differ.
	}
	digest := func(b []byte) types.Pair {
		sum := md5.Sum(b)
		return pairs.WithContentMd5(base64.StdEncoding.EncodeToString(sum[:]))
	}
	for _, size := range []int{limit, limit + 1, 2 * limit, 2*limit + 1} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			want := content[:size]
			var seen int
			n, err := s.Write("file", bytes.NewReader(content), int64(size), digest(want), pairs.WithIoCallback(func(b []byte) { seen += len(b) }))
			if err != nil || n != int64(size) || seen != size {
				t.Fatalf("wrote %d, callback saw %d: %v", n, seen, err)
			}
			var buf bytes.Buffer
			if _, err := s.Read("file", &buf); err != nil || !bytes.Equal(buf.Bytes(), want) {
				t.Fatalf("content differs, read %d bytes: %v", buf.Len(), err)
			}
		})
	}
	t.Run("short input", func(t *testing.T) {
		if _, err := s.Write("file", bytes.NewReader(content[:limit]), limit+1); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatal(err)
		}
	})
	t.Run("wrong MD5", func(t *testing.T) {
		for _, size := range []int{limit, limit + 1} {
			if _, err := s.Write("file", bytes.NewReader(content), int64(size), digest(nil)); err == nil {
				t.Fatalf("accepted %d bytes with a wrong MD5", size)
			}
		}
	})
}

func TestWriteRetry(t *testing.T) {
	t.Parallel() // The SDK waits about four seconds before retrying.
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("comp") == "range" {
			body, _ := io.ReadAll(r.Body)
			bodies = append(bodies, string(body))
			if len(bodies) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	srv, err := NewServicer(pairs.WithCredential("hmac:audit:dGVzdA=="), pairs.WithEndpoint(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	// The root directory always exists, so the only requests are the creation and the ranges.
	if _, err = srv.(*Service).storageFor("share").Write("file", strings.NewReader("hello"), 5); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 2 || bodies[1] != "hello" {
		t.Fatalf("range bodies %q", bodies)
	}
}
