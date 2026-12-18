package uss

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

type listTransport func(*http.Request) string

func (fn listTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(fn(r))), Request: r}, nil
}

func ussFixture(t *testing.T, fn listTransport) *Storage {
	t.Helper()
	store, err := NewStorager(pairs.WithCredential("hmac:fake:test"), pairs.WithName("bucket"))
	if err != nil {
		t.Fatal(err)
	}
	s := store.(*Storage)
	s.bucket.SetHTTPClient(&http.Client{Transport: fn})
	return s
}

func TestResumeUSS(t *testing.T) {
	s := ussFixture(t, func(r *http.Request) string {
		if strings.HasSuffix(r.URL.Path, "/sub") {
			return `{"files":[{"name":"b","type":"text/plain"}],"iter":"g2gCZAAEbmV4dGQAA2VvZg"}`
		}
		switch r.Header.Get("X-List-Iter") {
		case "":
			return `{"files":[{"name":"a","type":"text/plain"},{"name":"sub","type":"folder"}],"iter":"next"}`
		case "next":
			return `{"files":[{"name":"c","type":"text/plain"}],"iter":"g2gCZAAEbmV4dGQAA2VvZg"}`
		default:
			t.Fatal("bad marker")
			return ""
		}
	})
	for _, tt := range []struct {
		mode          types.ListMode
		second, token string
	}{
		{types.ListModeDir, "dir/sub", "next"}, {types.ListModePrefix, "dir/sub/b", "dir/sub/b"},
	} {
		it, err := s.List("dir", pairs.WithListMode(tt.mode))
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range []string{"dir/a", tt.second} {
			o, err := it.Next()
			if err != nil || o.Path != want {
				t.Fatalf("item %d: got %v, %v", i, o, err)
			}
			if i == 0 && tt.mode == types.ListModeDir && it.ContinuationToken() != "" {
				t.Fatal("early page token")
			}
		}
		if it.ContinuationToken() != tt.token {
			t.Fatalf("bad token %q", it.ContinuationToken())
		}
		resumed, err := s.List("dir", pairs.WithListMode(tt.mode), pairs.WithContinuationToken(it.ContinuationToken()))
		if err != nil {
			t.Fatal(err)
		}
		for _, cur := range []*types.ObjectIterator{it, resumed} {
			o, err := cur.Next()
			if err != nil || o.Path != "dir/c" {
				t.Fatalf("final item: %v, %v", o, err)
			}
			if _, err := cur.Next(); err != types.IterateDone || cur.ContinuationToken() != "" {
				t.Fatalf("end: %v", err)
			}
		}
	}
}

func TestUSSRepeatedMarker(t *testing.T) {
	s := ussFixture(t, func(r *http.Request) string { return `{"files":[],"iter":"same"}` })
	it, err := s.List("", pairs.WithListMode(types.ListModeDir), pairs.WithContinuationToken("same"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = it.Next(); !errors.Is(err, io.ErrNoProgress) {
		t.Fatal(err)
	}
}
