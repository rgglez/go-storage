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
package webdav_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/services/webdav"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func TestConnection(t *testing.T) {
	store, err := services.NewStoragerFromString("webdav:///docs/?endpoint=https://dav.example.com/remote.php/dav/files/user/&credential=basic:myuser:mypassword")
	if err != nil {
		t.Fatal(err)
	}
	if store.Metadata().WorkDir != "/docs/" {
		t.Fatal(store.Metadata())
	}
}

func TestInvalidConfig(t *testing.T) {
	for _, tc := range []struct{ endpoint, credential, dir string }{
		{"", "basic:u:p", ""},
		{"ftp://example.com", "basic:u:p", ""},
		{"https://example.com?key=private", "basic:u:p", ""},
		{"https://u:private@example.com", "basic:u:p", ""},
		{"https://example.com", "basic:u:private", "/../outside"},
		{"https://example.com", "", ""},
		{"https://example.com", "basic:user", ""},
		{"https://example.com", "other:u:private", ""},
	} {
		st, err := webdav.NewStorager(pairs.WithEndpoint(tc.endpoint), pairs.WithCredential(tc.credential), pairs.WithWorkDir(tc.dir))
		var init services.InitError
		if st != nil || !errors.As(err, &init) || !errors.Is(err, services.ErrRestrictionDissatisfied) || strings.Contains(err.Error(), "private") {
			t.Fatal(st, err)
		}
	}
	if _, err := webdav.NewServicer(); !errors.Is(err, types.ErrNotImplemented) {
		t.Fatal(err)
	}
}

func fixture(t *testing.T, h http.HandlerFunc, opts ...types.Pair) types.Storager {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if !ok || user != "user" || password != "private:pass" {
			t.Error("wrong authentication")
			w.WriteHeader(401)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/dav root/docs/") || r.URL.RawQuery != "" {
			t.Errorf("wrong path: %s", r.URL)
		}
		h(w, r)
	}))
	t.Cleanup(server.Close)
	st, err := services.NewStoragerFromMap(webdav.Type, map[string]any{"endpoint": server.URL + "/dav%20root/", "work_dir": "docs", "credential": "basic:user:private:pass"}, opts...)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(st.String(), "private") {
		t.Fatal("credential in String")
	}
	return st
}

const fileProps = `<resourcetype/><getcontentlength>6</getcontentlength><getcontenttype>text/plain</getcontenttype><getetag>"test"</getetag><getlastmodified>Mon, 02 Jan 2006 15:04:05 GMT</getlastmodified>`
const dirProps = `<resourcetype><collection/></resourcetype>`

func response(href, props string) string {
	return `<response><href>` + href + `</href><propstat><prop>` + props + `</prop><status>HTTP/1.1 200 OK</status></propstat><propstat><prop><displayname/></prop><status>HTTP/1.1 404 Not Found</status></propstat></response>`
}
func multi(w http.ResponseWriter, body string) {
	w.WriteHeader(207)
	fmt.Fprint(w, `<multistatus xmlns="DAV:">`+body+`</multistatus>`)
}

func TestProperties(t *testing.T) {
	st := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PROPFIND" || r.Header.Get("Depth") != "1" {
			t.Error(r.Method, r.Header.Get("Depth"))
		}
		multi(w, response("http://"+r.Host+"/dav%20root/docs/ni%C3%B1o%20%23%3F%25", fileProps)+response("/dav%20root/docs/", dirProps))
	})
	it, err := st.List("", pairs.WithListMode(types.ListModeDir))
	if err != nil {
		t.Fatal(err)
	}
	o, err := it.Next()
	if err != nil || o.Path != "niño #?%" || o.ID != "/docs/niño #?%" || !o.Mode.IsRead() || o.MustGetContentLength() != 6 || o.MustGetContentType() != "text/plain" || o.MustGetEtag() != `"test"` || o.MustGetLastModified().Year() != 2006 {
		t.Fatal(o, err)
	}
	if _, err = it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal(err)
	}
}

func TestRanges(t *testing.T) {
	for _, code := range []int{200, 206, 416} {
		st := fixture(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "PROPFIND" {
				multi(w, response(r.URL.EscapedPath(), fileProps))
				return
			}
			if r.Method != "GET" || r.Header.Get("Range") != "bytes=2-4" || r.Header.Get("Accept-Encoding") != "identity" {
				t.Error("wrong range", r.Header.Get("Range"))
			}
			switch code {
			case 200:
				fmt.Fprint(w, "abcdef")
			case 206:
				w.Header().Set("Content-Range", "bytes 2-4/6")
				w.WriteHeader(206)
				fmt.Fprint(w, "cde")
			case 416:
				w.WriteHeader(416)
			}
		}, webdav.WithDefaultStoragePairs(types.DefaultStoragePairs{Read: []types.Pair{pairs.WithSize(3)}}))
		var dst, cb strings.Builder
		n, err := st.Read("/docs/a", &dst, pairs.WithOffset(2), pairs.WithIoCallback(func(b []byte) { cb.Write(b) }))
		want := "cde"
		if code == 416 {
			want = ""
		}
		if err != nil || n != int64(len(want)) || dst.String() != want || cb.String() != want {
			t.Fatal(code, n, err, dst.String(), cb.String())
		}
		if n, err = st.Read("a", io.Discard, pairs.WithSize(0)); n != 0 || err != nil {
			t.Fatal(n, err)
		}
	}
}

func TestNoRequest(t *testing.T) {
	st := fixture(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected request", r.Method) })
	for _, key := range []string{"../escape", "/other", "dir/../file", "dir//file"} {
		if _, err := st.Stat(key); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Fatal(key, err)
		}
	}
	if err := st.Delete("/docs/"); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if _, err := st.Write("key", strings.NewReader("abc"), 4); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if _, err := st.List("", pairs.WithListMode(types.ListModePart)); !errors.Is(err, services.ErrListModeInvalid) {
		t.Fatal(err)
	}
	if _, err := st.Read("key", io.Discard, pairs.WithOffset(-1)); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := st.StatWithContext(ctx, "key"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestHTTPFailures(t *testing.T) {
	for _, tc := range []struct {
		code int
		want error
	}{
		{301, services.ErrUnexpected}, {401, services.ErrPermissionDenied}, {403, services.ErrPermissionDenied},
		{404, services.ErrObjectNotExist}, {423, services.ErrRestrictionDissatisfied}, {429, services.ErrRequestThrottled}, {503, services.ErrServiceInternal},
	} {
		st := fixture(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/dav root/docs/key" {
				t.Error("followed redirect")
			}
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(tc.code)
		})
		_, err := st.Stat("key")
		if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "private") {
			t.Fatal(tc.code, err)
		}
	}
}

func TestFailedProperties(t *testing.T) {
	for _, body := range []string{
		response("/dav%20root/other/key", fileProps),
		response("https://other.example/dav%20root/docs/key", fileProps),
		response("/dav%20root/docs/key", ""),
		`<response><href>/dav%20root/docs/key</href><status>HTTP/1.1 403 Forbidden</status></response>`,
		`<response>`,
	} {
		st := fixture(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "PROPFIND" {
				t.Error("modified unknown target", r.Method)
			}
			multi(w, body)
		})
		if err := st.Delete("key"); err == nil {
			t.Errorf("ignored failed lookup: %s", body)
		}
	}
}

func TestTransferErrors(t *testing.T) {
	st := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "PROPFIND":
			multi(w, response(r.URL.EscapedPath(), fileProps))
		case "COPY", "MOVE":
			if r.Header.Get("Destination") != "http://"+r.Host+"/dav%20root/docs/to%20%23" || r.Header.Get("Overwrite") != "T" {
				t.Error("wrong transfer headers")
			}
			multi(w, `<response><href>/dav%20root/docs/to%20%23</href><status>HTTP/1.1 423 Locked</status></response>`)
		default:
			t.Error(r.Method)
		}
	})
	for _, op := range []func(string, string, ...types.Pair) error{st.Copy, st.Move} {
		if err := op("src", "to #"); err == nil {
			t.Fatal("reported a failed transfer as successful")
		}
	}
}
