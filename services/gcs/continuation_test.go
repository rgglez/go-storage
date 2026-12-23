// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package gcs

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

func TestResumeObjects(t *testing.T) {
	const token = "next+/="
	s := fakeStore(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("prefix") != "" || q.Get("delimiter") != "/" {
			t.Errorf("unexpected directory query %v", q)
		}
		w.Header().Set("Content-Type", "application/json")
		switch q.Get("pageToken") {
		case "":
			// The SDK may buffer more than the adapter's old 200-item batch.
			fmt.Fprint(w, `{"items":[`)
			for i := 0; i < 202; i++ {
				fmt.Fprintf(w, `{"name":"%03d"},`, i)
			}
			fmt.Fprintf(w, `{"name":"202"}],"prefixes":[%q],"nextPageToken":%q}`, stagingPrefix, token)
		case token:
			fmt.Fprint(w, `{"nextPageToken":"last"}`)
		case "last":
			fmt.Fprint(w, `{"items":[{"name":"last"}]}`)
		default:
			t.Errorf("unexpected request %v", r.URL)
			http.Error(w, "unexpected token", 400)
		}
	})
	mode := pairs.WithListMode(types.ListModeDir)
	it, err := s.List("/", mode)
	if err != nil || it.ContinuationToken() != "" {
		t.Fatalf("initial state: %v", err)
	}
	for i := 0; i < 203; i++ {
		o, err := it.Next()
		if err != nil || o.Path != fmt.Sprintf("%03d", i) {
			t.Fatalf("item %d: %v, %v", i, o, err)
		}
		if i < 202 && it.ContinuationToken() != "" {
			t.Fatalf("premature checkpoint at %d", i)
		}
	}
	if got := it.ContinuationToken(); got != token {
		t.Fatalf("got checkpoint %q, want %q", got, token)
	}
	it, err = s.List("/", mode, pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil || it.ContinuationToken() != "" {
		t.Fatalf("resume: %v", err)
	}
	o, err := it.Next()
	if err != nil || o.Path != "last" || it.ContinuationToken() != "" {
		t.Fatalf("last item: %v, %v", o, err)
	}
	if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal(err)
	}
}

func TestResumeBuckets(t *testing.T) {
	fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("pageToken") == "next" {
			fmt.Fprint(w, `{"items":[{"name":"second"}]}`)
			return
		}
		fmt.Fprint(w, `{"items":[{"name":"first"}],"nextPageToken":"next"}`)
	})
	srv, err := NewServicer(WithProjectID("project"))
	if err != nil {
		t.Fatal(err)
	}
	it, err := srv.List()
	if err != nil {
		t.Fatal(err)
	}
	b, err := it.Next()
	if err != nil || b.Metadata().Name != "first" || it.ContinuationToken() != "next" {
		t.Fatalf("first bucket: %v, %v", b, err)
	}
	it, err = srv.List(pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	b, err = it.Next()
	if err != nil || b.Metadata().Name != "second" || it.ContinuationToken() != "" {
		t.Fatalf("second bucket: %v, %v", b, err)
	}
	if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal(err)
	}
}

func TestResumeUploadsAndParts(t *testing.T) {
	const first = "0f8fad5b-d9cb-469f-a165-70867728950e"
	const second = "0f8fad5b-d9cb-469f-a165-70867728950f"
	a, _ := stagingKey("work/key", first)
	b, _ := stagingKey("work/key", second)
	s := fakeStore(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		if q.Get("prefix") == a+"/" {
			switch q.Get("pageToken") {
			case "":
				fmt.Fprintf(w, `{"items":[{"name":%q,"generation":"42"}],"nextPageToken":"more"}`, partKey(a, 0))
			case "more":
				fmt.Fprintf(w, `{"items":[{"name":"%s/c0-00000"}],"nextPageToken":"last"}`, a)
			case "last":
				fmt.Fprintf(w, `{"items":[{"name":%q,"generation":"43"}]}`, partKey(a, 1))
			default:
				http.Error(w, "unexpected part token", 400)
			}
			return
		}
		if q.Get("pageToken") == "next" {
			fmt.Fprintf(w, `{"items":[{"name":%q}]}`, b)
			return
		}
		fmt.Fprintf(w, `{"items":[{"name":%q}],"prefixes":["%s/"],"nextPageToken":"next"}`, a, a)
	})
	mode := pairs.WithListMode(types.ListModePart)
	it, err := s.List("key", mode)
	if err != nil {
		t.Fatal(err)
	}
	o, err := it.Next()
	if err != nil || o.MustGetMultipartID() != first || it.ContinuationToken() != "next" {
		t.Fatalf("first upload: %v, %v", o, err)
	}
	it, err = s.List("key", mode, pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	other, err := it.Next()
	if err != nil || other.MustGetMultipartID() != second || it.ContinuationToken() != "" {
		t.Fatalf("second upload: %v, %v", other, err)
	}
	parts, err := s.ListMultipart(o)
	if err != nil {
		t.Fatal(err)
	}
	p, err := parts.Next()
	if err != nil || p.Index != 0 || p.ETag != "42" || parts.ContinuationToken() != "more" {
		t.Fatalf("first part: %v, %v", p, err)
	}
	parts, err = s.ListMultipart(o, pairs.WithContinuationToken(parts.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	p, err = parts.Next()
	if err != nil || p.Index != 1 || p.ETag != "43" || parts.ContinuationToken() != "" {
		t.Fatalf("second part: %v, %v", p, err)
	}
	if _, err := parts.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal(err)
	}
}

func TestRepeatedPageToken(t *testing.T) {
	s := fakeStore(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"items":[{"name":"work/file"}],"nextPageToken":"same"}`)
	})
	it, err := s.List("", pairs.WithContinuationToken("same"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := it.Next(); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("repeated page: %v", err)
	}
}
