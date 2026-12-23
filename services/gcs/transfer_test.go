package gcs

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// fakeServer points the SDK at handler through the emulator variable.
func fakeServer(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Setenv("STORAGE_USE_GRPC", "")
	t.Setenv("STORAGE_EMULATOR_HOST", server.URL)
}

func fakeStore(t *testing.T, handler http.HandlerFunc) *Storage {
	t.Helper()
	fakeServer(t, handler)
	s, err := NewStorager(pairs.WithName("bucket"), pairs.WithWorkDir("/work/"))
	if err != nil {
		t.Fatal(err)
	}
	return s.(*Storage)
}

func TestTransferFeatures(t *testing.T) {
	s := fakeStore(t, func(http.ResponseWriter, *http.Request) {})
	f := s.Features()
	if !f.Copy || !f.CreateMultipart || !f.WriteMultipart || !f.ListMultipart || !f.CompleteMultipart {
		t.Fatalf("transfer features disabled: %+v", f)
	}
}

func TestStageNames(t *testing.T) {
	const id = "0f8fad5b-d9cb-469f-a165-70867728950e"
	stage, err := stagingKey("work/a b/ñ", id)
	if err != nil {
		t.Fatal(err)
	}
	if key, got, ok := parseStage(stage); !ok || key != "work/a b/ñ" || got != id {
		t.Fatalf("round trip: %q %q %v", key, got, ok)
	}
	for _, tc := range [][2]string{{"key", "not-a-uuid"}, {"key", strings.ToUpper(id)}, {"", id}, {stagingPrefix + "x", id}} {
		if _, err := stagingKey(tc[0], tc[1]); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Errorf("accepted %q", tc)
		}
	}
	if i, ok := partIndex(stage, partKey(stage, 42)); !ok || i != 42 {
		t.Fatal("part name")
	}
	for _, name := range []string{stage + "/c0-00000", stage + "/0001", stage + "/-0001", stage + "x/00001"} {
		if _, ok := partIndex(stage, name); ok {
			t.Errorf("accepted %q as a part", name)
		}
	}
}

func TestWriteChecks(t *testing.T) {
	var uploads atomic.Int32
	var body atomic.Value
	s := fakeStore(t, func(w http.ResponseWriter, r *http.Request) {
		uploads.Add(1)
		b, _ := io.ReadAll(r.Body)
		body.Store(string(b))
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"name":"work/key","size":"3","generation":"7"}`))
	})
	if _, err := s.Write("key", strings.NewReader("abc"), 5); err == nil {
		t.Fatal("accepted a short source")
	}
	if _, err := s.Write("key", strings.NewReader("abc"), 3, pairs.WithContentMd5("bad")); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatalf("invalid MD5: %v", err)
	}
	if n := uploads.Load(); n != 0 {
		t.Fatalf("sent %d uploads for rejected writes", n)
	}
	if _, err := s.Write("key", strings.NewReader("abc"), 3, pairs.WithContentMd5("kAFQmDzST7DWlj99KOF/cg==")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.Load().(string), `"md5Hash":"kAFQmDzST7DWlj99KOF/cg=="`) {
		t.Fatalf("MD5 not sent as given: %s", body.Load())
	}
}

func TestListPaging(t *testing.T) {
	// Two pages from a server that honours page tokens. The staging object
	// must stay hidden.
	s := fakeStore(t, func(w http.ResponseWriter, r *http.Request) {
		var items []string
		token := ""
		start, end := 0, 150
		if r.URL.Query().Get("pageToken") == "next" {
			start, end = 150, 250
		} else {
			token = `,"nextPageToken":"next"`
			items = append(items, fmt.Sprintf(`{"name":"%sx.y"}`, stagingPrefix))
		}
		for i := start; i < end; i++ {
			items = append(items, fmt.Sprintf(`{"name":"work/%03d"}`, i))
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"items":[%s]%s}`, strings.Join(items, ","), token)
	})
	it, err := s.List("")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for {
		o, err := it.Next()
		if errors.Is(err, types.IterateDone) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if seen[o.Path] || strings.HasPrefix(o.ID, stagingPrefix) {
			t.Fatalf("unexpected %q", o.Path)
		}
		seen[o.Path] = true
		want := ""
		if len(seen) == 150 {
			want = "next"
		}
		if got := it.ContinuationToken(); got != want {
			t.Fatalf("checkpoint after %d items: got %q, want %q", len(seen), got, want)
		}
	}
	if len(seen) != 250 {
		t.Fatalf("listed %d of 250 objects", len(seen))
	}
}

func TestMultipartValidation(t *testing.T) {
	var requests atomic.Int32
	s := fakeStore(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.NotFound(w, r)
	})
	o := s.Create("key", pairs.WithMultipartID("0f8fad5b-d9cb-469f-a165-70867728950e"))
	for _, tc := range []struct {
		index int
		size  int64
		r     io.Reader
	}{{-1, 1, strings.NewReader("x")}, {maxParts, 1, strings.NewReader("x")}, {0, maxPartSize + 1, strings.NewReader("x")}, {0, 1, nil}} {
		if _, _, err := s.WriteMultipart(o, tc.r, tc.size, tc.index); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Errorf("index %d size %d: %v", tc.index, tc.size, err)
		}
	}
	if _, _, err := s.WriteMultipart(o, nil, 0, 0, pairs.WithContentMd5("bad")); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Errorf("invalid MD5: %v", err)
	}
	for _, parts := range [][]*types.Part{
		nil,
		{nil},
		{{Index: 0, ETag: "abc"}},
		{{Index: 0, ETag: "0"}},
		{{Index: maxParts, ETag: "1"}},
		{{Index: 1, ETag: "1"}, {Index: 1, ETag: "2"}},
	} {
		if err := s.CompleteMultipart(o, parts); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Errorf("parts %v: %v", parts, err)
		}
	}
	if n := requests.Load(); n != 0 {
		t.Fatalf("sent %d requests for invalid input", n)
	}
	if _, _, err := s.WriteMultipart(s.Create("key"), nil, 0, 0); !errors.Is(err, services.ErrObjectModeInvalid) {
		t.Fatalf("published object accepted: %v", err)
	}
}
