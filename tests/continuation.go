// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package tests

import (
	"errors"
	"fmt"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

// TestResumeListing exercises adapters with a 200-key page size. The store must have an empty, disposable working directory.
func TestResumeListing(t *testing.T, store types.Storager) {
	t.Helper()
	// The adapter requests up to 200 keys. Keep one object on the next page.
	const count = 201
	for i := 0; i < count; i++ {
		key := fmt.Sprintf("item-%03d", i)
		if _, err := store.Write(key, nil, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := store.Delete(key); err != nil {
				t.Error(err)
			}
		})
	}
	for _, mode := range []types.ListMode{types.ListModePrefix, types.ListModeDir} {
		it, err := store.List("", pairs.WithListMode(mode))
		if err != nil {
			t.Fatal(err)
		}
		resumed := false
		for i := 0; i < count; i++ {
			o, err := it.Next()
			if err != nil {
				t.Fatalf("item %d in mode %v: %v", i, mode, err)
			}
			if want := fmt.Sprintf("item-%03d", i); o.Path != want {
				t.Fatalf("item %d in mode %v: got %q, want %q", i, mode, o.Path, want)
			}
			if token := it.ContinuationToken(); token != "" {
				if i == count-1 {
					t.Fatal("checkpoint on the final page")
				}
				it, err = store.List("", pairs.WithListMode(mode), pairs.WithContinuationToken(token))
				if err != nil {
					t.Fatal(err)
				}
				resumed = true
			}
		}
		if _, err := it.Next(); !errors.Is(err, types.IterateDone) || !resumed {
			t.Fatalf("listing did not resume and finish: %v", err)
		}
	}
}

// TestResumeObjectPage checks a two-page fixture with two visible entries on
// the first page and one on the last. Filtered pages may occur in between.
func TestResumeObjectPage(t *testing.T, store types.Storager, path string, mode types.ListMode, want [3]string) {
	t.Helper()
	list := func(opts ...types.Pair) *types.ObjectIterator {
		t.Helper()
		it, err := store.List(path, append(opts, pairs.WithListMode(mode))...)
		if err != nil {
			t.Fatal(err)
		}
		if it.ContinuationToken() != "" {
			t.Fatal("checkpoint before the first item")
		}
		return it
	}
	it := list()
	for i, name := range want {
		o, err := it.Next()
		if err != nil || o == nil || o.Path != name {
			t.Fatalf("item %d: got %v, %v, want %q", i, o, err, name)
		}
		token := it.ContinuationToken()
		if i == 1 {
			if token == "" {
				t.Fatal("missing checkpoint at the page boundary")
			}
			it = list(pairs.WithContinuationToken(token))
		} else if token != "" {
			t.Fatalf("unexpected checkpoint after %q", name)
		}
	}
	if _, err := it.Next(); !errors.Is(err, types.IterateDone) || it.ContinuationToken() != "" {
		t.Fatalf("expected end of listing, got %v", err)
	}
}

// TestResumePartPage expects one part on each of two pages.
func TestResumePartPage(t *testing.T, store types.Storager, upload *types.Object, first, last int) {
	t.Helper()
	it, err := store.ListMultipart(upload)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := it.Next(); err != nil || p.Index != first || it.ContinuationToken() == "" {
		t.Fatalf("first part %v, token %q, error %v", p, it.ContinuationToken(), err)
	}
	it, err = store.ListMultipart(upload, pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	if p, err := it.Next(); err != nil || p.Index != last || it.ContinuationToken() != "" {
		t.Fatalf("resumed part %v, token %q, error %v", p, it.ContinuationToken(), err)
	}
	if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal(err)
	}
}

// TestResumeUploadPage expects two sessions for the same key on separate pages.
func TestResumeUploadPage(t *testing.T, store types.Storager, key, first, last string) {
	t.Helper()
	mode := pairs.WithListMode(types.ListModePart)
	it, err := store.List(key, mode)
	if err != nil {
		t.Fatal(err)
	}
	if o, err := it.Next(); err != nil || o.Path != key || o.MustGetMultipartID() != first || it.ContinuationToken() == "" {
		t.Fatalf("first upload %v, token %q, error %v", o, it.ContinuationToken(), err)
	}
	it, err = store.List(key, mode, pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	if o, err := it.Next(); err != nil || o.Path != key || o.MustGetMultipartID() != last || it.ContinuationToken() != "" {
		t.Fatalf("resumed upload %v, token %q, error %v", o, it.ContinuationToken(), err)
	}
	if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal(err)
	}
}
