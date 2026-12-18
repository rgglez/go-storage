package onedrive

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/goh-chunlin/go-onedrive/onedrive"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

type listTransport func(*http.Request) string

func (fn listTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(fn(r))), Request: r}, nil
}

func driveFixture(fn listTransport) *Storage {
	return &Storage{workDir: "/", client: &onedriveClient{client: onedrive.NewClient(&http.Client{Transport: fn})}}
}

func TestResumeDrive(t *testing.T) {
	calls := 0
	s := driveFixture(func(r *http.Request) string {
		calls++
		if calls > 5 {
			t.Fatal("unexpected page request")
		}
		switch r.URL.Query().Get("$skiptoken") {
		case "":
			return `{"value":[{"name":"a"},{"name":"b"}],"@odata.nextLink":"https://example.invalid/?$skiptoken=a%2Bb%2F%3D&extra=2"}`
		case "a+b/=":
			return `{"value":[],"@odata.nextLink":"https://example.invalid/?%24skiptoken=next"}`
		case "next":
			return `{"value":[{"name":"c"}]}`
		default:
			t.Fatal("incorrect token")
			return ""
		}
	})
	it, err := s.List("dir")
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"dir/a", "dir/b"} {
		got, err := it.Next()
		if err != nil || got.Path != name {
			t.Fatalf("item %d: %v", i, err)
		}
		if i == 0 && it.ContinuationToken() != "" {
			t.Fatal("exposed next page too early")
		}
	}
	token := it.ContinuationToken()
	if token != "a+b/=" {
		t.Fatalf("token %q", token)
	}
	resumed, err := s.List("dir", pairs.WithContinuationToken(token))
	if err != nil {
		t.Fatal(err)
	}
	for _, cur := range []*types.ObjectIterator{it, resumed} {
		got, err := cur.Next()
		if err != nil || got.Path != "dir/c" || cur.ContinuationToken() != "" {
			t.Fatalf("last item: %v", err)
		}
		if _, err := cur.Next(); err != types.IterateDone {
			t.Fatal(err)
		}
	}
}

func TestDriveRepeatedMarker(t *testing.T) {
	s := driveFixture(func(r *http.Request) string {
		return `{"value":[{"name":"a"}],"@odata.nextLink":"https://example.invalid/?$skiptoken=same"}`
	})
	it, err := s.List("", pairs.WithContinuationToken("same"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = it.Next(); !errors.Is(err, io.ErrNoProgress) {
		t.Fatal(err)
	}
}
