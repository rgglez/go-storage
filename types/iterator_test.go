package types

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
)

func TestIteratorWithoutStatus(t *testing.T) {
	ctx := context.Background()
	for _, it := range []Continuable{NewBlockIterator(ctx, nil, nil), NewObjectIterator(ctx, nil, nil), NewPartIterator(ctx, nil, nil), NewStoragerIterator(ctx, nil, nil)} {
		if it.ContinuationToken() != "" {
			t.Errorf("%T: expected empty token", it)
		}
	}
}

func TestEmptyPage(t *testing.T) {
	calls := 0
	obj := &Object{}
	it := NewObjectIterator(context.Background(), func(_ context.Context, page *ObjectPage) error {
		calls++
		if calls == 1 {
			return nil
		}
		page.Data = []*Object{obj}
		return IterateDone
	}, nil)
	if got, err := it.Next(); got != obj || err != nil {
		t.Fatalf("object: %v, %v", got, err)
	}
	if _, err := it.Next(); err != IterateDone || calls != 2 {
		t.Fatalf("end: %v after %d calls", err, calls)
	}
}

func TestIteratorNoProgress(t *testing.T) {
	calls := 0
	it := NewObjectIterator(context.Background(), func(_ context.Context, page *ObjectPage) error {
		calls++
		if calls > 100 {
			t.Fatal("unbounded pagination")
		}
		return nil
	}, nil)
	if _, err := it.Next(); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("expected no progress, got %v", err)
	}
}

type testStatus struct{ token string }

func (s *testStatus) ContinuationToken() string { return s.token }

func TestPageTokenBoundaries(t *testing.T) {
	s := &testStatus{}
	calls := 0
	it := NewObjectIterator(context.Background(), func(_ context.Context, p *ObjectPage) error {
		calls++
		p.Data = append(p.Data, &Object{}, &Object{})
		if calls == 1 {
			s.token = "next"
			return nil
		}
		return IterateDone
	}, s)
	for i, want := range []string{"", "next", "", ""} {
		if _, err := it.Next(); err != nil {
			t.Fatal(err)
		}
		if got := it.ContinuationToken(); got != want {
			t.Fatalf("item %d: got %q, want %q", i, got, want)
		}
	}
	if _, err := it.Next(); err != IterateDone || it.ContinuationToken() != "" {
		t.Fatal("stale final page")
	}
}

func TestTypedNilStatus(t *testing.T) {
	var s *testStatus
	it := NewPartIterator(context.Background(), func(_ context.Context, p *PartPage) error {
		p.Data = append(p.Data, &Part{})
		return nil
	}, s)
	if _, err := it.Next(); err != nil || it.ContinuationToken() != "" {
		t.Fatal("typed nil status")
	}
}

func TestPathCursorProgress(t *testing.T) {
	calls := 0
	cur := &ObjectPathCursor{After: "marker"}
	it := NewObjectIterator(context.Background(), func(_ context.Context, p *ObjectPage) error {
		calls++
		if calls <= 110 {
			p.Data = append(p.Data, &Object{Path: fmt.Sprint(calls)})
			return nil
		}
		p.Data = append(p.Data, &Object{Path: "marker"}, &Object{Path: "after"})
		return fmt.Errorf("end: %w", IterateDone)
	}, cur)
	if o, err := it.Next(); err != nil || o.Path != "after" || it.ContinuationToken() != "after" {
		t.Fatalf("resume: %v, %v", o, err)
	}
	if _, err := it.Next(); err != IterateDone || it.ContinuationToken() != "" {
		t.Fatal("invalid end position")
	}
}

func TestIteratorCancellationAndPageError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	it := NewBlockIterator(ctx, func(_ context.Context, _ *BlockPage) error { cancel(); return nil }, nil)
	if _, err := it.Next(); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	failure := errors.New("page failed")
	page := NewStoragerIterator(context.Background(), func(_ context.Context, p *StoragerPage) error {
		p.Data = append(p.Data, nil)
		return failure
	}, &testStatus{token: "unsafe"})
	if _, err := page.Next(); !errors.Is(err, failure) || page.ContinuationToken() != "" {
		t.Fatal("partial failed page exposed a token")
	}
}
