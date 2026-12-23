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
package gdrive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"

	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func testDrive(t *testing.T, workDir string) *Storage {
	t.Helper()
	var mu sync.Mutex
	files := make(map[string]drive.File)
	data := make(map[string][]byte)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		out := json.NewEncoder(w)
		q := r.URL.Query()
		path := strings.TrimPrefix(r.URL.Path, "/upload")
		path = strings.TrimPrefix(path, "/drive/v3/files")
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/"), "/copy")
		file, found := files[id]
		switch {
		case r.Method == "GET" && path == "":
			query := q.Get("q")
			if !strings.Contains(query, " in parents and trashed = false") {
				t.Errorf("bad search %s", query)
			}
			page := drive.FileList{}
			if query == "name = 'ambiguous' and 'root' in parents and trashed = false" {
				if q.Get("pageToken") == "" {
					page.NextPageToken = "next"
				}
				page.Files = []*drive.File{{Id: "dup" + page.NextPageToken}}
			}
			if query == "'root' in parents and trashed = false" && q.Get("pageToken") == "" {
				out.Encode(drive.FileList{NextPageToken: "after-empty"})
				return
			}
			for _, f := range files {
				if f.Trashed {
					continue
				}
				name := strings.ReplaceAll(f.Name, "'", "\\'")
				if query == fmt.Sprintf("name = '%s' and '%s' in parents and trashed = false", name, f.Parents[0]) || query == fmt.Sprintf("'%s' in parents and trashed = false", f.Parents[0]) {
					page.Files = append(page.Files, &f)
				}
			}
			out.Encode(page)
		case r.Method == "POST" && path == "":
			var metadata io.Reader = r.Body
			var content []byte
			if q.Get("uploadType") == "multipart" {
				_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				reader := multipart.NewReader(r.Body, params["boundary"])
				part, err := reader.NextPart()
				if err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				b, err := io.ReadAll(part)
				if err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				metadata = bytes.NewReader(b)
				part, err = reader.NextPart()
				if err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				content, err = io.ReadAll(part)
				if err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
			}
			if err := json.NewDecoder(metadata).Decode(&file); err != nil || len(file.Parents) != 1 || file.Parents[0] == "" {
				t.Errorf("bad metadata %+v, %v", file, err)
				w.WriteHeader(400)
				return
			}
			file.Id = uuid.NewString()
			files[file.Id] = file
			data[file.Id] = content
			out.Encode(file)
		case !found:
			http.Error(w, "unknown file ID", 404)
		case r.Method == "GET" && q.Get("alt") == "media":
			w.Write(data[id])
		case r.Method == "GET":
			out.Encode(file)
		case r.Method == "DELETE":
			delete(files, id)
			delete(data, id)
			w.WriteHeader(204)
		case r.Method == "PATCH" || (r.Method == "POST" && strings.HasSuffix(path, "/copy")):
			var update drive.File
			if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			if update.Trashed {
				if file.Name == "locked" {
					http.Error(w, "cannot trash", 403)
					return
				}
				file.Trashed = true
			} else {
				if file.Name == "fail" {
					http.Error(w, "injected failure", 500)
					return
				}
				file.Name = update.Name
				if r.Method == "POST" {
					if len(update.Parents) != 1 {
						t.Error("missing copy parent")
						w.WriteHeader(400)
						return
					}
					file.Id = uuid.NewString()
					data[file.Id] = data[id]
					file.Parents = update.Parents
				} else if add := q.Get("addParents"); add != "" {
					if q.Get("removeParents") != file.Parents[0] || add == file.Parents[0] {
						t.Error("wrong parent change")
					}
					file.Parents = []string{add}
				} else if q.Has("removeParents") || len(update.Parents) > 0 {
					t.Error("unexpected parent change")
				}
			}
			files[file.Id] = file
			out.Encode(file)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(400)
		}
	}))
	return driveStore(t, workDir, server)
}

func driveStore(t *testing.T, workDir string, server *httptest.Server) *Storage {
	t.Helper()
	t.Cleanup(server.Close)
	svc, err := drive.NewService(t.Context(), option.WithEndpoint(server.URL+"/drive/v3/"), option.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatal(err)
	}
	cache, err := initCache(100, 1024, 64)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cache.Close)
	f := Factory{}
	s := &Storage{service: svc, workDir: workDir, cache: cache, features: f.storageFeatures()}
	if !s.Features().Copy || !s.Features().Move {
		t.Fatal("missing transfer feature")
	}
	return s
}

func TestCopier(t *testing.T) {
	s := testDrive(t, "/")
	tests.TestCopier(t, s)
	tests.TestCopierWithDir(t, s)
}

func TestMover(t *testing.T) {
	s := testDrive(t, "/work/")
	tests.TestMover(t, s)
	tests.TestMoverWithDir(t, s)
}

func TestTransferPaths(t *testing.T) {
	s := testDrive(t, "/work/")
	if _, err := s.Write("a/b", strings.NewReader("new"), 3); err != nil {
		t.Fatal(err)
	}
	if err := s.Copy("a/b", "/other/o'neil"); err != nil {
		t.Fatal(err)
	}
	if err := s.Move("/other/o'neil", "c/d"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Stat("/other/o'neil"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatal(err)
	}
	if err := s.Move("c/d", "c/e"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a/b", "/work/c/e"} {
		var buf bytes.Buffer
		if _, err := s.Read(name, &buf); err != nil || buf.String() != "new" {
			t.Fatalf("%q = %q, %v", name, buf.String(), err)
		}
	}
}

func TestTransferSafety(t *testing.T) {
	s := testDrive(t, "/")
	for _, name := range []string{"fail", "old", "ok", "locked"} {
		if _, err := s.Write(name, strings.NewReader(name), int64(len(name))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.CreateDir("folder"); err != nil {
		t.Fatal(err)
	}
	for _, transfer := range []func(context.Context, string, string, ...types.Pair) error{s.CopyWithContext, s.MoveWithContext} {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := transfer(ctx, "ok", "old"); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if err := transfer(t.Context(), "missing", "old"); !errors.Is(err, services.ErrObjectNotExist) {
			t.Fatal(err)
		}
		if err := transfer(t.Context(), "folder", "old"); !errors.Is(err, services.ErrObjectModeInvalid) {
			t.Fatal(err)
		}
		if err := transfer(t.Context(), "ok", "ambiguous"); !errors.Is(err, services.ErrCapabilityInsufficient) {
			t.Fatal(err)
		}
		if err := transfer(t.Context(), "old", "/old"); err != nil {
			t.Fatal(err)
		}
		if err := transfer(t.Context(), "fail", "old"); err == nil {
			t.Fatal("ignored transfer failure")
		}
		var buf bytes.Buffer
		if _, err := s.Read("old", &buf); err != nil || buf.String() != "old" {
			t.Fatalf("old = %q, %v", buf.String(), err)
		}
	}
	if err := s.Copy("ok", "locked"); err == nil || !strings.Contains(err.Error(), "could not trash") {
		t.Fatal(err)
	}
	if _, err := s.Stat("locked"); !errors.Is(err, services.ErrCapabilityInsufficient) {
		t.Fatal(err)
	}
}

func TestListAfterMove(t *testing.T) {
	s := testDrive(t, "/")
	for _, name := range []string{"src", "dst"} {
		if _, err := s.Write(name, strings.NewReader(name), int64(len(name))); err != nil {
			t.Fatal(err)
		}
		id, err := s.pathToId(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		s.cache.Set(name, id, 1)
	}
	s.cache.Wait()
	if err := s.Move("src", "dst"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"src", "dst"} {
		if _, ok := s.getCache(name); ok {
			t.Fatalf("stale cache for %q", name)
		}
	}
	it, err := s.List("")
	if err != nil {
		t.Fatal(err)
	}
	obj, err := it.Next()
	if err != nil || obj.Path != "dst" {
		t.Fatalf("first entry = %v, %v", obj, err)
	}
	if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatalf("expected end, got %v", err)
	}
}

func TestResumeDirectory(t *testing.T) {
	s := driveStore(t, "/", httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("q") != "'root' in parents and trashed = false" {
			t.Errorf("unexpected query %v", q)
		}
		switch q.Get("pageToken") {
		case "":
			fmt.Fprint(w, `{"files":[{"name":"a"},{"name":"b"}],"nextPageToken":"next+/="}`)
		case "next+/=":
			fmt.Fprint(w, `{"nextPageToken":"last"}`)
		case "last":
			fmt.Fprint(w, `{"files":[{"name":"c"}]}`)
		default:
			t.Errorf("unexpected page token %v", q)
			http.Error(w, "bad token", 400)
		}
	})))
	tests.TestResumeObjectPage(t, s, "", types.ListModeDir, [3]string{"a", "b", "c"})
}
