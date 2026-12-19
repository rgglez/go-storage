package tests

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

func TestResumeListing(t *testing.T) {
	if os.Getenv("STORAGE_S3_INTEGRATION_TEST") != "on" {
		t.Skip("S3 integration disabled")
	}
	store := setupTest(t)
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
			if err != nil || o.Path != fmt.Sprintf("item-%03d", i) {
				t.Fatalf("unexpected object at %d: %v", i, err)
			}
			if token := it.ContinuationToken(); token != "" {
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
