package onedrive

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
)

func TestReadRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("sent credentials to download URL")
		}
		switch r.Header.Get("Range") {
		case "bytes=2-3":
			w.Header().Set("Content-Range", "bytes 2-3/6")
			w.WriteHeader(http.StatusPartialContent)
			io.WriteString(w, "cd")
		case "bytes=8-10":
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		default:
			io.WriteString(w, "abcdef")
		}
	}))
	defer server.Close()
	s := driveFixture(func(*http.Request) string {
		return fmt.Sprintf(`{"size":6,"@microsoft.graph.downloadUrl":%q}`, server.URL)
	})
	var out, observed bytes.Buffer
	n, err := s.Read("key", &out, pairs.WithOffset(2), pairs.WithSize(2), pairs.WithIoCallback(func(p []byte) { observed.Write(p) }))
	if err != nil || n != 2 || out.String() != "cd" || observed.String() != "cd" {
		t.Fatalf("range: %d %q %q %v", n, out.String(), observed.String(), err)
	}
	out.Reset()
	n, err = s.Read("key", &out, pairs.WithOffset(3))
	if err != nil || n != 3 || out.String() != "def" {
		t.Fatalf("ignored range: %d %q %v", n, out.String(), err)
	}
	for _, opt := range []struct{ offset, size int64 }{{8, 3}, {1, 0}} {
		if n, err = s.Read("key", io.Discard, pairs.WithOffset(opt.offset), pairs.WithSize(opt.size)); err != nil || n != 0 {
			t.Fatalf("empty: %d %v", n, err)
		}
	}
	if _, err = s.Read("key", io.Discard, pairs.WithSize(-1)); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatalf("negative: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = s.ReadWithContext(ctx, "key", io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
