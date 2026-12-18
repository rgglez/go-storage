package types

import (
	"context"
	"errors"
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
