package uss

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
)

func TestReadRange(t *testing.T) {
	var header string
	s := ussFixture(t, func(r *http.Request) string {
		header = r.Header.Get("Range")
		return "abcdef"
	})
	var out, observed bytes.Buffer
	n, err := s.Read("key", &out, pairs.WithOffset(2), pairs.WithSize(2), pairs.WithIoCallback(func(p []byte) { observed.Write(p) }))
	if err != nil || n != 2 || out.String() != "cd" || observed.String() != "cd" || header != "bytes=2-3" {
		t.Fatalf("range: %q %d %q %q %v", header, n, out.String(), observed.String(), err)
	}
	if n, err = s.Read("key", io.Discard, pairs.WithOffset(8)); err != nil || n != 0 {
		t.Fatalf("past EOF: %d %v", n, err)
	}
	if _, err = s.Read("key", io.Discard, pairs.WithOffset(-1)); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatalf("negative: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = s.ReadWithContext(ctx, "key", io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

type responseFunc func(*http.Request) (*http.Response, error)

func (fn responseFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestReadCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := ussFixture(t, nil)
	s.transport = responseFunc(func(r *http.Request) (*http.Response, error) {
		cancel()
		if r.Context().Err() == nil {
			t.Fatal("request ignored cancellation")
		}
		return nil, r.Context().Err()
	})
	if _, err := s.ReadWithContext(ctx, "key", io.Discard); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}
