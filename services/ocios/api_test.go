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
package ocios

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

type pendingUpload struct {
	key   string
	parts map[int][]byte
}

type fixture struct {
	sync.Mutex
	t       *testing.T
	pub     *rsa.PublicKey
	bucket  string
	objects map[string][]byte
	pending map[string]*pendingUpload
	serial  int
}

func local(t *testing.T) (*Service, *Storage) {
	t.Helper()
	srv, st, err := New(
		pairs.WithCredential(testConfig(t)),
		pairs.WithLocation("us-phoenix-1"),
		pairs.WithName("test"),
		pairs.WithWorkDir("/data/"),
		WithCompartment("test-compartment"),
	)
	if err != nil {
		t.Fatal(err)
	}
	c := st.(*Storage).client
	if c.endpoint != "https://objectstorage.us-phoenix-1.oraclecloud.com" {
		t.Fatal(c.endpoint)
	}
	f := &fixture{t: t, pub: &c.key.PublicKey, objects: map[string][]byte{}, pending: map[string]*pendingUpload{}}
	server := httptest.NewTLSServer(f)
	t.Cleanup(server.Close)
	c.endpoint = server.URL
	c.transport = server.Client().Transport
	return srv.(*Service), st.(*Storage)
}

func TestServicer(t *testing.T)           { srv, _ := local(t); tests.TestServicer(t, srv) }
func TestStorager(t *testing.T)           { _, st := local(t); tests.TestStorager(t, st) }
func TestMultiparter(t *testing.T)        { _, st := local(t); tests.TestMultiparter(t, st) }
func TestMultipartRoundTrip(t *testing.T) { _, st := local(t); tests.TestMultipartRoundTrip(t, st) }

var authFields = regexp.MustCompile(`^Signature version="1",keyId="ocid1.tenancy.oc1..test/ocid1.user.oc1..test/aa:bb:cc",algorithm="rsa-sha256",headers="([^"]+)",signature="([^"]+)"$`)

// Verify the signature against the actual wire request including the escaped
// query, rather than signing the request again with the adapter.
func (f *fixture) verify(r *http.Request, data []byte) bool {
	match := authFields.FindStringSubmatch(r.Header.Get("Authorization"))
	if match == nil || !strings.HasPrefix(match[1], "(request-target) host date") {
		return false
	}
	if _, err := http.ParseTime(r.Header.Get("Date")); err != nil {
		return false
	}
	if r.Method == "POST" {
		sum := sha256.Sum256(data)
		if r.Header.Get("x-content-sha256") != base64.StdEncoding.EncodeToString(sum[:]) || !strings.Contains(match[1], "x-content-sha256") {
			return false
		}
	}
	if (r.Method == "POST" || r.Method == "PUT") && (!strings.Contains(match[1], "content-length") || int64(len(data)) != r.ContentLength) {
		return false
	}
	var lines []string
	for _, field := range strings.Fields(match[1]) {
		value := r.Header.Get(field)
		switch field {
		case "(request-target)":
			value = strings.ToLower(r.Method) + " " + r.RequestURI
		case "host":
			value = r.Host
		case "content-length":
			value = strconv.FormatInt(r.ContentLength, 10)
		}
		lines = append(lines, field+": "+value)
	}
	hash := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	sig, err := base64.StdEncoding.DecodeString(match[2])
	return err == nil && rsa.VerifyPKCS1v15(f.pub, crypto.SHA256, hash[:], sig) == nil
}

func (f *fixture) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	if !f.verify(r, data) {
		f.t.Errorf("invalid signature on %s %s", r.Method, r.RequestURI)
		w.WriteHeader(401)
		return
	}
	f.Lock()
	defer f.Unlock()
	path := r.URL.Path
	q := r.URL.Query()
	enc := json.NewEncoder(w)
	const base = "/n/ns/b"
	switch {
	case path == "/n" && r.Method == "GET":
		enc.Encode("ns")
	case path == base && r.Method == "POST":
		var in struct{ Name, CompartmentID string }
		if json.Unmarshal(data, &in) != nil || in.CompartmentID != "test-compartment" || in.Name == "" {
			w.WriteHeader(400)
			return
		}
		f.bucket = in.Name
		w.WriteHeader(201)
	case path == base && r.Method == "GET":
		if q.Get("compartmentId") != "test-compartment" {
			w.WriteHeader(403)
			return
		}
		switch q.Get("page") {
		case "":
			w.Header().Set("opc-next-page", "skip")
			enc.Encode([]map[string]string{{"name": "first"}})
			return
		case "skip":
			w.Header().Set("opc-next-page", "p+2")
			enc.Encode([]string{})
			return
		}
		if q.Get("page") != "p+2" {
			w.WriteHeader(400)
			return
		}
		enc.Encode([]map[string]string{{"name": f.bucket}})
	case path == base+"/"+f.bucket && f.bucket != "":
		if r.Method == "DELETE" {
			f.bucket = ""
		}
		w.WriteHeader(204)
	case path == base+"/test/o" && r.Method == "GET":
		var names []string
		for k := range f.objects {
			if strings.HasPrefix(k, q.Get("prefix")) && k >= q.Get("start") {
				names = append(names, k)
			}
		}
		sort.Strings(names)
		var items []map[string]any
		var prefixes []string
		next := ""
		for i, k := range names {
			if i == 3 {
				next = k
				break
			}
			if q.Get("delimiter") == "/" {
				if dir, _, ok := strings.Cut(strings.TrimPrefix(k, q.Get("prefix")), "/"); ok {
					prefixes = append(prefixes, q.Get("prefix")+dir+"/")
					continue
				}
			}
			items = append(items, map[string]any{"name": k, "size": len(f.objects[k]), "etag": "item"})
		}
		enc.Encode(map[string]any{"objects": items, "prefixes": prefixes, "nextStartWith": next})
	case strings.HasPrefix(path, base+"/test/o/"):
		key := strings.TrimPrefix(path, base+"/test/o/")
		if key == "data/ambiguous" {
			w.WriteHeader(404)
			enc.Encode(map[string]string{"code": "NotAuthorizedOrNotFound"})
			return
		}
		if key == "data/denied" {
			w.WriteHeader(403)
			return
		}
		switch r.Method {
		case "PUT":
			f.objects[key] = data
			w.WriteHeader(200)
		case "GET", "HEAD":
			b, ok := f.objects[key]
			if !ok {
				w.WriteHeader(404)
				return
			}
			w.Header().Set("ETag", "test")
			http.ServeContent(w, r, "object", time.Unix(1234, 0), bytes.NewReader(b))
		case "DELETE":
			if _, ok := f.objects[key]; !ok {
				w.WriteHeader(404)
				return
			}
			delete(f.objects, key)
			w.WriteHeader(204)
		}
	case path == base+"/test/u" && r.Method == "POST":
		var in struct{ Object string }
		if json.Unmarshal(data, &in) != nil || in.Object == "" {
			w.WriteHeader(400)
			return
		}
		f.serial++
		id := fmt.Sprintf("id+/%d", f.serial)
		f.pending[id] = &pendingUpload{key: in.Object, parts: map[int][]byte{}}
		enc.Encode(map[string]string{"object": in.Object, "uploadId": id})
	case path == base+"/test/u" && r.Method == "GET":
		var uploads []map[string]string
		for id, u := range f.pending {
			uploads = append(uploads, map[string]string{"object": u.key, "uploadId": id})
		}
		sort.Slice(uploads, func(i, j int) bool { return uploads[i]["uploadId"] < uploads[j]["uploadId"] })
		if len(uploads) == 2 {
			switch q.Get("page") {
			case "":
				w.Header().Set("opc-next-page", "skip")
				uploads = uploads[:1]
			case "skip":
				w.Header().Set("opc-next-page", "last")
				uploads = []map[string]string{{"object": "other", "uploadId": "unrelated"}}
			case "last":
				uploads = uploads[1:]
			default:
				w.WriteHeader(400)
				return
			}
		}
		enc.Encode(uploads)
	case strings.HasPrefix(path, base+"/test/u/"):
		id := q.Get("uploadId")
		u := f.pending[id]
		if u == nil || u.key != strings.TrimPrefix(path, base+"/test/u/") {
			w.WriteHeader(404)
			return
		}
		switch r.Method {
		case "DELETE":
			delete(f.pending, id)
			w.WriteHeader(204)
		case "PUT":
			n, err := strconv.Atoi(q.Get("uploadPartNum"))
			if err != nil || n < 1 || n > 10000 {
				w.WriteHeader(400)
				return
			}
			u.parts[n] = data
			w.Header().Set("ETag", fmt.Sprintf("part-%d", n))
		case "GET":
			var nums []int
			for n := range u.parts {
				nums = append(nums, n)
			}
			sort.Ints(nums)
			var parts []map[string]any
			for i, n := range nums {
				if i == 0 && q.Get("page") == "second" {
					continue
				}
				if len(parts) > 0 {
					w.Header().Set("opc-next-page", "second")
					break
				}
				parts = append(parts, map[string]any{"partNumber": n, "size": len(u.parts[n]), "etag": fmt.Sprintf("part-%d", n)})
			}
			enc.Encode(parts)
		case "POST":
			var in struct {
				PartsToCommit []struct {
					PartNum int
					Etag    string
				}
			}
			if json.Unmarshal(data, &in) != nil || len(in.PartsToCommit) == 0 {
				w.WriteHeader(400)
				return
			}
			var result []byte
			prev := 0
			for _, p := range in.PartsToCommit {
				b, ok := u.parts[p.PartNum]
				if !ok || p.PartNum <= prev || p.Etag != fmt.Sprintf("part-%d", p.PartNum) {
					w.WriteHeader(400)
					return
				}
				result = append(result, b...)
				prev = p.PartNum
			}
			delete(f.pending, id)
			f.objects[u.key] = result
			w.Header().Set("ETag", "complete")
		}
	default:
		w.WriteHeader(404)
	}
}

func TestRequestErrors(t *testing.T) {
	srv, st := local(t)
	if _, err := srv.Get("../x"); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	srv.f.Compartment = ""
	if _, err := srv.Create("bucket"); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if _, err := srv.List(); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if err := st.Delete("denied"); !errors.Is(err, services.ErrPermissionDenied) {
		t.Fatal(err)
	}
	if err := st.Delete("ambiguous"); !errors.Is(err, services.ErrPermissionDenied) {
		t.Fatal("ambiguous 404 silently treated as success")
	}
	if _, err := st.Stat("missing"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := st.ReadWithContext(ctx, "missing", io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := st.Read("key", io.Discard, pairs.WithOffset(math.MaxInt64), pairs.WithSize(2)); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if _, err := st.Write("key", nil, -1); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if _, err := st.Write("key", strings.NewReader("short"), 6); err == nil {
		t.Fatal("short upload succeeded")
	}
	if _, err := st.Stat("key"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatal(err)
	}
}

func TestObjectKeysAndPagination(t *testing.T) {
	_, st := local(t)
	for _, key := range []string{"a 1", "a+2", "a?3", "a/ñ %4", "a#5"} {
		if _, err := st.Write(key, strings.NewReader("abcdef"), 5, pairs.WithContentType("text/plain")); err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		if _, err := st.Read(key, &b, pairs.WithOffset(1), pairs.WithSize(3)); err != nil || b.String() != "bcd" {
			t.Fatal(b.String(), err)
		}
	}
	it, err := st.List("a")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for {
		obj, err := it.Next()
		if errors.Is(err, types.IterateDone) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, obj.Path)
		if len(names) == 3 {
			if it.ContinuationToken() == "" {
				t.Fatal("missing object checkpoint")
			}
			it, err = st.List("a", pairs.WithContinuationToken(it.ContinuationToken()))
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if strings.Join(names, ",") != "a 1,a#5,a+2,a/ñ %4,a?3" {
		t.Fatal(names)
	}
	it, err = st.List("", pairs.WithListMode(types.ListModeDir))
	if err != nil {
		t.Fatal(err)
	}
	for {
		obj, err := it.Next()
		if err != nil {
			t.Fatal("missing directory", err)
		}
		if obj.Mode.IsDir() && obj.Path == "a/" {
			break
		}
	}
}

func TestFailedCommitCanResume(t *testing.T) {
	_, st := local(t)
	obj, err := st.CreateMultipart("key")
	if err != nil {
		t.Fatal(err)
	}
	id := pairs.WithMultipartID(obj.MustGetMultipartID())
	if _, _, err := st.WriteMultipart(obj, nil, 0, 10000); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	_, part, err := st.WriteMultipart(obj, strings.NewReader("ok"), 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	wrong := *part
	wrong.ETag = "stale"
	if err := st.CompleteMultipart(obj, []*types.Part{&wrong}); err == nil || !obj.Mode.IsPart() {
		t.Fatal(err)
	}
	resumed, err := st.Stat("key", id)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CompleteMultipart(resumed, []*types.Part{part}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Stat("key", id); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatal(err)
	}
}

func TestDirectoryMarker(t *testing.T) {
	srv, st := local(t)
	mode := pairs.WithObjectMode(types.ModeDir)
	if st.Create("dir", mode) != nil {
		t.Fatal("virtual directories must be opt-in")
	}
	if err := srv.f.WithPairs(pairs.WithEnableVirtualDir()); err != nil {
		t.Fatal(err)
	}
	st = srv.f.storageFor(srv.client, "test")
	marker := st.Create("dir", mode)
	if marker == nil || marker.ID != "data/dir/" || !marker.Mode.IsDir() {
		t.Fatal(marker)
	}
	for _, key := range []string{"dir/", "dir/child"} {
		if _, err := st.Write(key, nil, 0); err != nil {
			t.Fatal(err)
		}
	}
	if obj, err := st.Stat("dir", mode); err != nil || !obj.Mode.IsDir() {
		t.Fatal(obj, err)
	}
	if err := st.Delete("dir", mode); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Stat("dir/child"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Stat("dir", mode); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatal(err)
	}
}

func TestResumeMultipart(t *testing.T) {
	_, s := local(t)
	a, err := s.CreateMultipart("key")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateMultipart("key")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("uploads", func(t *testing.T) {
		tests.TestResumeUploadPage(t, s, "key", a.MustGetMultipartID(), b.MustGetMultipartID())
	})
	for _, i := range []int{2, 8} {
		if _, _, err := s.WriteMultipart(b, strings.NewReader("x"), 1, i); err != nil {
			t.Fatal(err)
		}
	}
	tests.TestResumePartPage(t, s, b, 2, 8)
}

func TestResumeBuckets(t *testing.T) {
	s, _ := local(t)
	if _, err := s.Create("second"); err != nil {
		t.Fatal(err)
	}
	it, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if st, err := it.Next(); err != nil || st.Metadata().Name != "first" || it.ContinuationToken() == "" {
		t.Fatal(st, err)
	}
	it, err = s.List(pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	if st, err := it.Next(); err != nil || st.Metadata().Name != "second" || it.ContinuationToken() != "" {
		t.Fatal(st, err)
	}
}
