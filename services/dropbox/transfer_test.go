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
package dropbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

type entry struct {
	Kind string `json:".tag"`
	ID   string `json:"id"`
	Rev  string `json:"rev,omitempty"`
	data []byte
}

func testDropbox(t *testing.T, workDir string) *Storage {
	t.Helper()
	var mu sync.Mutex
	entries := make(map[string]entry)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer test" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		var arg struct {
			Path   string `json:"path"`
			From   string `json:"from_path"`
			To     string `json:"to_path"`
			Rename bool   `json:"autorename"`
			Rev    string `json:"parent_rev"`
		}
		var body io.Reader = r.Body
		if header := r.Header.Get("Dropbox-API-Arg"); header != "" {
			body = strings.NewReader(header)
		}
		if err := json.NewDecoder(body).Decode(&arg); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if strings.Contains(arg.Path, "//") || strings.Contains(arg.To, "//") || arg.Rename {
			t.Errorf("invalid argument %+v", arg)
		}
		out := json.NewEncoder(w)
		key := strings.ToLower(arg.Path)
		item, found := entries[key]
		switch r.URL.Path {
		case "/upload", "/create_folder_v2":
			item = entry{Kind: "file", ID: "id:" + uuid.NewString(), Rev: "abc123456"}
			if r.URL.Path == "/upload" {
				item.data, _ = io.ReadAll(r.Body)
				out.Encode(item)
			} else {
				item.Kind = "folder"
				out.Encode(map[string]entry{"metadata": item})
			}
			entries[key] = item
		case "/download":
			if !found {
				w.WriteHeader(409)
				return
			}
			metadata, _ := json.Marshal(item)
			w.Header().Set("Dropbox-API-Result", string(metadata))
			w.Write(item.data)
		case "/get_metadata":
			if !found {
				w.WriteHeader(409)
				fmt.Fprint(w, `{"error_summary":"path/not_found/...", "error":{".tag":"path","path":{".tag":"not_found"}}}`)
				return
			}
			out.Encode(item)
		case "/delete_v2":
			if !found {
				w.WriteHeader(409)
				fmt.Fprint(w, `{"error_summary":"path_lookup/not_found/..."}`)
				return
			}
			if strings.Contains(key, ".go-storage-") && arg.Rev != item.Rev {
				t.Error("unconditional backup deletion")
			}
			delete(entries, key)
			out.Encode(map[string]entry{"metadata": item})
		case "/move_v2", "/copy_v2":
			from := arg.From
			for path, e := range entries {
				if e.ID == arg.From {
					from = path
					break
				}
			}
			item, found = entries[from]
			to := strings.ToLower(arg.To)
			if !found || item.Kind != "file" {
				t.Errorf("invalid source %q", arg.From)
				w.WriteHeader(409)
				return
			}
			if _, exists := entries[to]; exists {
				t.Errorf("destination already exists %s", to)
				w.WriteHeader(409)
				return
			}
			if from == "/work/fail" {
				http.Error(w, "injected failure", 500)
				return
			}
			if r.URL.Path == "/move_v2" {
				delete(entries, from)
			} else {
				item.ID = "id:" + uuid.NewString()
			}
			entries[to] = item
			out.Encode(map[string]entry{"metadata": item})
		default:
			t.Errorf("unexpected %s", r.URL)
			w.WriteHeader(400)
		}
	}))
	t.Cleanup(func() {
		server.Close()
		for path := range entries {
			if strings.Contains(path, ".go-storage-") {
				t.Errorf("backup left at %s", path)
			}
		}
	})
	sto, err := NewStorager(pairs.WithCredential("apikey:test"), pairs.WithWorkDir(workDir))
	if err != nil {
		t.Fatal(err)
	}
	s := sto.(*Storage)
	s.config.URLGenerator = func(_, _, route string) string { return server.URL + "/" + route }
	if !s.Features().Copy || !s.Features().Move {
		t.Fatal("missing transfer feature")
	}
	return s
}

func TestCopier(t *testing.T) {
	s := testDropbox(t, "/")
	tests.TestCopier(t, s)
	tests.TestCopierWithDir(t, s)
}

func TestMover(t *testing.T) {
	s := testDropbox(t, "/work/")
	tests.TestMover(t, s)
	tests.TestMoverWithDir(t, s)
}

func TestRelocationSafety(t *testing.T) {
	s := testDropbox(t, "/work/")
	for _, name := range []string{"fail", "old", "ok"} {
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
		if err := transfer(t.Context(), "old", "/work/OLD"); err != nil {
			t.Fatal(err)
		}
		if err := transfer(t.Context(), "fail", "/work/old"); err == nil {
			t.Fatal("ignored failure")
		}
		for _, name := range []string{"old", "fail"} {
			var buf bytes.Buffer
			if _, err := s.Read(name, &buf); err != nil || buf.String() != name {
				t.Fatalf("%s = %q, %v", name, buf.String(), err)
			}
		}
	}
	if err := s.Copy("ok", "/other/foo +%"); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := s.Read("ok", &buf); err != nil || buf.String() != "ok" {
		t.Fatalf("copy source %q, %v", buf.String(), err)
	}
	if err := s.Move("/other/foo +%", "new"); err != nil {
		t.Fatal(err)
	}
	if err := s.Move("/other/foo +%", "new"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatal(err)
	}
}

type cancelCopyTransport struct {
	base   http.RoundTripper
	cancel context.CancelFunc
}

func (c cancelCopyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Path == "/copy_v2" {
		c.cancel()
	}
	return c.base.RoundTrip(req)
}

func TestCancelDuringReplacement(t *testing.T) {
	s := testDropbox(t, "/")
	for _, name := range []string{"src", "dst"} {
		if _, err := s.Write(name, strings.NewReader(name), int64(len(name))); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.config.Client.Transport = cancelCopyTransport{s.config.Client.Transport, cancel}
	if err := s.CopyWithContext(ctx, "src", "dst"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := s.Read("dst", &buf); err != nil || buf.String() != "dst" {
		t.Fatalf("destination after cancel = %q, %v", buf.String(), err)
	}
}

func TestResumeFolder(t *testing.T) {
	for _, mode := range []types.ListMode{types.ListModeDir, types.ListModePrefix} {
		t.Run(mode.String(), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var arg struct {
					Path, Cursor string
					Recursive    bool
				}
				if err := json.NewDecoder(r.Body).Decode(&arg); err != nil {
					t.Error(err)
				}
				switch r.URL.Path {
				case "/list_folder":
					if arg.Path != "/work/dir" || arg.Recursive != mode.IsPrefix() {
						t.Errorf("unexpected listing %+v", arg)
					}
					fmt.Fprint(w, `{"entries":[{".tag":"folder","name":"child","id":"id:a"},{".tag":"file","name":"b","id":"id:b"}],"cursor":"next+/=","has_more":true}`)
				case "/list_folder/continue":
					if arg.Cursor != "next+/=" {
						t.Errorf("unexpected cursor %q", arg.Cursor)
					}
					dir := "/work/dir"
					if mode.IsPrefix() {
						dir += "/child"
					}
					fmt.Fprintf(w, `{"entries":[{".tag":"file","name":"c","id":"id:c","path_display":"%s/c"}],"cursor":"future","has_more":false}`, dir)
				default:
					t.Errorf("unexpected route %v", r.URL)
					http.Error(w, "bad route", 400)
				}
			}))
			t.Cleanup(server.Close)
			sto, err := NewStorager(pairs.WithCredential("apikey:test"), pairs.WithWorkDir("/work/"))
			if err != nil {
				t.Fatal(err)
			}
			sto.(*Storage).config.URLGenerator = func(_, _, route string) string { return server.URL + "/" + route }
			last := "dir/c"
			if mode.IsPrefix() {
				last = "dir/child/c"
			}
			tests.TestResumeObjectPage(t, sto, "dir", mode, [3]string{"dir/child/", "dir/b", last})
		})
	}
}
