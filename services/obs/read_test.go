package obs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/huaweicloud/huaweicloud-sdk-go-obs/obs"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	// Match net/http server-side canonicalization of SDK header names.
	req := r.Clone(r.Context())
	req.Header = make(http.Header)
	for k, v := range r.Header {
		req.Header[http.CanonicalHeaderKey(k)] = v
	}
	return f(req)
}

// Exercise the SDK's HTTP serialization and response handling without a network.
func testStore(t *testing.T, fn transportFunc, opts ...types.Pair) *Storage {
	t.Helper()
	store, err := NewStorager(append([]types.Pair{pairs.WithCredential("hmac:test:fake"),
		pairs.WithEndpoint("http:127.0.0.1:1"), pairs.WithName("bucket"), pairs.WithWorkDir("/work/")}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	s := store.(*Storage)
	s.client.Close()
	s.client, err = obs.New("test", "fake", "http://127.0.0.1:1", obs.WithHttpClient(&http.Client{Transport: fn}), obs.WithMaxRetryCount(0))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.client.Close)
	return s
}

type trackedBody struct {
	io.Reader
	closes   int
	closeErr error
}

func (b *trackedBody) Close() error {
	b.closes++
	return b.closeErr
}

func TestReadRanges(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		opts                     []types.Pair
		wantRange                string
		status                   int
		contentRange, body, want string
	}{
		{"full", nil, "", 200, "", "abcdef", "abcdef"},
		{"offset", []types.Pair{pairs.WithOffset(2)}, "bytes=2-", 206, "bytes 2-5/6", "cdef", "cdef"},
		{"one", []types.Pair{pairs.WithSize(1)}, "bytes=0-0", 206, "bytes 0-0/6", "a", "a"},
		{"slice", []types.Pair{pairs.WithOffset(2), pairs.WithSize(2)}, "bytes=2-3", 206, "bytes 2-3/6", "cd", "cd"},
		{"ignored", []types.Pair{pairs.WithOffset(2), pairs.WithSize(2)}, "bytes=2-3", 200, "", "abcdef", "cd"},
		{"past end", []types.Pair{pairs.WithOffset(7)}, "bytes=7-", 416, "", "<Error><Code>InvalidRange</Code></Error>", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &trackedBody{Reader: strings.NewReader(tc.body)}
			s := testStore(t, func(r *http.Request) (*http.Response, error) {
				if r.Method != "GET" || r.URL.Path != "/bucket/work/object" || r.Header.Get("Range") != tc.wantRange {
					t.Errorf("GET path %q, range %q", r.URL.Path, r.Header.Get("Range"))
				}
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Range": {tc.contentRange}}, Body: body}, nil
			})
			var dst, callback bytes.Buffer
			opts := append(tc.opts, pairs.WithIoCallback(func(p []byte) { callback.Write(p) }))
			n, err := s.Read("object", &dst, opts...)
			if err != nil || n != int64(len(tc.want)) || dst.String() != tc.want || callback.String() != tc.want || body.closes != 1 {
				t.Fatalf("n=%d dst=%q callback=%q closes=%d err=%v", n, dst.String(), callback.String(), body.closes, err)
			}
		})
	}
}

func TestReadValidation(t *testing.T) {
	s := testStore(t, func(*http.Request) (*http.Response, error) { t.Fatal("unexpected HTTP request"); return nil, nil })
	if n, err := s.Read("key", io.Discard, pairs.WithSize(0)); err != nil || n != 0 {
		t.Fatalf("size zero: %d %v", n, err)
	}
	for _, opt := range []types.Pair{pairs.WithOffset(-1), pairs.WithSize(-1)} {
		if _, err := s.Read("key", io.Discard, opt); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.ReadWithContext(ctx, "key", io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

type failedWriter struct{ err error }

func (w failedWriter) Write([]byte) (int, error) { return 0, w.err }

func TestReadFailureClosesBody(t *testing.T) {
	writeErr, closeErr := errors.New("write"), errors.New("close")
	for _, tc := range []struct {
		name   string
		dst    io.Writer
		status int
		want   error
	}{
		{"write", failedWriter{writeErr}, 200, writeErr},
		{"close", io.Discard, 200, closeErr},
		{"bad range", io.Discard, 206, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &trackedBody{Reader: strings.NewReader("data"), closeErr: closeErr}
			s := testStore(t, func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: body}, nil
			})
			_, err := s.Read("key", tc.dst)
			if body.closes != 1 || err == nil || (tc.want != nil && !errors.Is(err, tc.want)) || (tc.want == nil && errors.Is(err, closeErr)) {
				t.Fatalf("closes=%d err=%v", body.closes, err)
			}
		})
	}
}

func TestStatUsesHead(t *testing.T) {
	body := &trackedBody{Reader: strings.NewReader("")}
	s := testStore(t, func(r *http.Request) (*http.Response, error) {
		if r.Method != "HEAD" || r.URL.Path != "/bucket/work/key" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Length": {"7"}}, Body: body}, nil
	})
	o, err := s.Stat("key")
	if err != nil || o.MustGetContentLength() != 7 || body.closes != 1 {
		t.Fatalf("stat: %v, closes=%d", err, body.closes)
	}
}

func TestFeatures(t *testing.T) {
	s := testStore(t, nil)
	f := s.Features()
	if !f.Read || !f.CreateMultipart || !f.WriteMultipart || !f.ListMultipart || !f.CompleteMultipart {
		t.Fatal("missing read or multipart operations")
	}
}
