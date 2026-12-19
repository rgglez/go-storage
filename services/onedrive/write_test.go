package onedrive

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func TestFragmentUpload(t *testing.T) {
	var puts, cancels atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("Graph token on upload URL")
		}
		if r.Method == http.MethodDelete {
			cancels.Add(1)
			w.WriteHeader(204)
			return
		}
		puts.Add(1)
		data, err := io.ReadAll(r.Body)
		if err != nil || string(data) != "abc" || r.Header.Get("Content-Range") != "bytes 0-2/3" || r.Header.Get("Content-Type") != "text/plain" {
			t.Errorf("upload %q %v", data, err)
		}
		w.WriteHeader(201)
	}))
	defer server.Close()
	s := driveFixture(func(r *http.Request) string {
		if r.Method != http.MethodPost {
			t.Errorf("method %s", r.Method)
		}
		return fmt.Sprintf(`{"uploadUrl":%q}`, server.URL)
	})
	var seen strings.Builder
	n, err := s.Write("key", iotest.OneByteReader(strings.NewReader("abcde")), 3, pairs.WithContentType("text/plain"), pairs.WithIoCallback(func(p []byte) { seen.Write(p) }))
	if n != 3 || err != nil || seen.String() != "abc" {
		t.Fatalf("upload %d %q %v", n, seen.String(), err)
	}
	if _, err = s.Write("short", strings.NewReader("xy"), 3); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if puts.Load() != 1 || cancels.Load() != 1 {
		t.Fatalf("got %d uploads, %d cancellations", puts.Load(), cancels.Load())
	}
}

func TestEmptyWriteAndOptions(t *testing.T) {
	calls := 0
	s := driveFixture(func(r *http.Request) string {
		calls++
		if r.Method != http.MethodPut || !strings.HasSuffix(r.URL.Path, ":/content") || r.ContentLength != 0 {
			t.Errorf("unexpected empty upload: %s %s", r.Method, r.URL.Path)
		}
		return `{"size":0}`
	})
	if n, err := s.Write("key", nil, 0); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, err := s.Write("key", nil, 0, WithDescription("description")); !errors.Is(err, services.ErrCapabilityInsufficient) {
		t.Fatal(err)
	}
	if _, err := s.Write("key", strings.NewReader("abc"), 3, pairs.WithContentMd5("test")); !errors.Is(err, services.ErrCapabilityInsufficient) {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("got %d requests", calls)
	}
}

func TestDirectoryMode(t *testing.T) {
	s := driveFixture(func(r *http.Request) string {
		if r.Method != http.MethodGet {
			t.Error("deleted a directory in file mode")
		}
		return `{"name":"folder","folder":{}}`
	})
	mode := pairs.WithObjectMode(types.ModeDir)
	if !s.Create("folder", mode).Mode.IsDir() {
		t.Fatal("missing directory mode")
	}
	if o, err := s.Stat("folder", mode); err != nil || !o.Mode.IsDir() {
		t.Fatal(o, err)
	}
	if err := s.Delete("folder", pairs.WithObjectMode(types.ModeRead)); !errors.Is(err, services.ErrObjectModeInvalid) {
		t.Fatal(err)
	}
}
