package uss

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func TestWriteOptions(t *testing.T) {
	type marker struct{}
	ctx := context.WithValue(context.Background(), marker{}, "test")
	s := ussFixture(t, func(r *http.Request) string {
		if r.Context().Value(marker{}) != "test" {
			t.Fatal("missing context")
		}
		data, err := io.ReadAll(r.Body)
		if err != nil || string(data) != "abc" || r.Header.Get("Content-Type") != "text/plain" || r.Header.Get("Content-MD5") != "test" || r.ContentLength != 3 {
			t.Fatalf("request body %q %v", data, err)
		}
		return ""
	})
	n, err := s.WriteWithContext(ctx, "key", strings.NewReader("abcde"), 3, pairs.WithContentType("text/plain"), pairs.WithContentMd5("test"))
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestShortWriteAndDirectoryMode(t *testing.T) {
	s := ussFixture(t, func(r *http.Request) string {
		if r.Body != nil {
			io.Copy(io.Discard, r.Body)
		}
		return ""
	})
	if n, err := s.Write("short", strings.NewReader("xy"), 3); n != 2 || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("short write: %d %v", n, err)
	}
	if n, err := s.Write("empty", nil, 0); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	if _, err := s.Stat("file", pairs.WithObjectMode(types.ModeDir)); !errors.Is(err, services.ErrObjectModeInvalid) {
		t.Fatal(err)
	}
}
