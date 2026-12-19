package gcs

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
)

func TestLocalEmulator(t *testing.T) {
	t.Setenv("STORAGE_USE_GRPC", "")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", t.TempDir()+"/missing.json")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.URL.Path != "/storage/v1/b/test-bucket/o/key" {
			t.Errorf("unexpected request to %s or authentication header", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"name":"key","size":"42"}`))
	}))
	defer server.Close()
	for _, host := range []string{server.URL, strings.TrimPrefix(server.URL, "http://")} {
		t.Setenv("STORAGE_EMULATOR_HOST", host)
		s, err := NewStorager(pairs.WithName("test-bucket"))
		if err != nil {
			t.Fatal(err)
		}
		o, err := s.Stat("key")
		if err != nil {
			t.Fatal(err)
		}
		if size, ok := o.GetContentLength(); !ok || size != 42 {
			t.Fatal("missing emulator response")
		}
	}
}

func TestEmulatorIsolation(t *testing.T) {
	t.Setenv("STORAGE_USE_GRPC", "")
	for _, host := range []string{"", "https://storage.googleapis.com", "http://localhost.example", "http://user@127.0.0.1:4443", "http://127.0.0.1:4443/path", "://"} {
		t.Setenv("STORAGE_EMULATOR_HOST", host)
		if _, err := NewServicer(); err == nil {
			t.Errorf("accepted unauthenticated configuration %q", host)
		}
	}
	cred := pairs.WithCredential("base64:" + base64.StdEncoding.EncodeToString([]byte(`{"type":"authorized_user","client_id":"test","client_secret":"test","refresh_token":"test"}`)))
	t.Setenv("STORAGE_EMULATOR_HOST", "")
	if _, err := NewServicer(cred); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STORAGE_EMULATOR_HOST", "localhost:4443")
	if _, err := NewServicer(cred); err == nil {
		t.Fatal("accepted credentials for emulator")
	}
}
