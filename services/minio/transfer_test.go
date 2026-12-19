package minio

import (
	"errors"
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

func fakeStore(t *testing.T, requests *atomic.Int32) *Storage {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	s, err := NewStorager(
		pairs.WithCredential("hmac:ak:sk"),
		pairs.WithEndpoint("http:"+strings.TrimPrefix(server.URL, "http://")),
		pairs.WithName("bucket"),
		pairs.WithWorkDir("/work/"),
	)
	if err != nil {
		t.Fatal(err)
	}
	return s.(*Storage)
}

func TestMultipartFeatures(t *testing.T) {
	var requests atomic.Int32
	s := fakeStore(t, &requests)
	f := s.Features()
	if !f.CreateMultipart || !f.WriteMultipart || !f.ListMultipart || !f.CompleteMultipart {
		t.Fatalf("multipart features disabled: %+v", f)
	}
	m := s.Metadata()
	if m.MustGetMultipartNumberMaximum() != maxParts || m.MustGetMultipartSizeMinimum() != minPartSize || m.MustGetMultipartSizeMaximum() != maxPartSize {
		t.Fatal("multipart limits")
	}
	if got := s.getAbsPath("/root/key"); got != "root/key" {
		t.Fatalf("absolute path: %q", got)
	}
	if got := s.getAbsPath("key"); got != "work/key" {
		t.Fatalf("relative path: %q", got)
	}
}

func TestInvalidInputSendsNothing(t *testing.T) {
	var requests atomic.Int32
	s := fakeStore(t, &requests)
	o := s.Create("key", pairs.WithMultipartID("upload"))
	for _, tc := range []struct {
		index int
		size  int64
		r     io.Reader
	}{{-1, 1, strings.NewReader("x")}, {maxParts, 1, strings.NewReader("x")}, {0, -1, strings.NewReader("x")}, {0, maxPartSize + 1, strings.NewReader("x")}, {0, 1, nil}} {
		if _, _, err := s.WriteMultipart(o, tc.r, tc.size, tc.index); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Errorf("index %d size %d: %v", tc.index, tc.size, err)
		}
	}
	if _, _, err := s.WriteMultipart(o, nil, 0, 0, pairs.WithContentMd5("bad")); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Errorf("invalid part MD5: %v", err)
	}
	if _, err := s.Write("key", strings.NewReader("abc"), 3, pairs.WithContentMd5("YWJj")); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Errorf("short MD5: %v", err)
	}
	for _, parts := range [][]*types.Part{
		nil,
		{nil},
		{{Index: 0}},
		{{Index: maxParts, ETag: "e"}},
		{{Index: 1, ETag: "a"}, {Index: 1, ETag: "b"}},
	} {
		if err := s.CompleteMultipart(o, parts); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Errorf("parts %v: %v", parts, err)
		}
	}
	if err := s.Delete("key", pairs.WithMultipartID("")); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Errorf("empty upload ID: %v", err)
	}
	if _, _, err := s.WriteMultipart(s.Create("key"), nil, 0, 0); !errors.Is(err, services.ErrObjectModeInvalid) {
		t.Errorf("published object accepted: %v", err)
	}
	if n := requests.Load(); n != 0 {
		t.Fatalf("sent %d requests for invalid input", n)
	}
}
