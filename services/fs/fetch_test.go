package fs

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
)

func TestFetch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sized":
			w.Header().Set("Content-Length", "7")
		case "/chunked":
			w.(http.Flusher).Flush()
		default:
			http.NotFound(w, r)
			return
		}
		w.Write([]byte("content"))
	}))
	defer server.Close()
	root := t.TempDir()
	s, err := NewStorager(pairs.WithWorkDir(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sized", "chunked"} {
		dst := filepath.Join(root, name)
		if err := os.WriteFile(dst, []byte("longer previous content"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := s.Fetch(name, server.URL+"/"+name); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got, err := os.ReadFile(dst); err != nil || string(got) != "content" {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
	if err := s.Fetch("missing", server.URL+"/missing"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Errorf("missing source: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "missing")); !os.IsNotExist(err) {
		t.Errorf("a failed fetch created the destination: %v", err)
	}
}
