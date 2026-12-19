package tests

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func TestMultipartRoundTrip(t *testing.T) {
	if os.Getenv("STORAGE_OBS_INTEGRATION_TEST") != "on" {
		t.Skip("OBS integration disabled")
	}
	store := setupTest(t)
	const path = "nested/parts.bin"
	t.Cleanup(func() {
		if err := store.Delete(path); err != nil {
			t.Error(err)
		}
	})
	start := func() *types.Object {
		o, err := store.CreateMultipartWithContext(t.Context(), path, pairs.WithContentType("application/octet-stream"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if o.Mode.IsPart() {
				if err := store.Delete(path, pairs.WithMultipartID(o.MustGetMultipartID())); err != nil {
					t.Error(err)
				}
			}
		})
		return o
	}

	// Use a full first part for servers that require at least 5 MiB.
	const boundary = 5 << 20
	o := start()
	first := bytes.Repeat([]byte("a"), boundary)
	for i, data := range [][]byte{first, []byte("tail")} {
		n, p, err := store.WriteMultipartWithContext(t.Context(), o, bytes.NewReader(data), int64(len(data)), i)
		if err != nil || n != int64(len(data)) || p.Index != i || p.ETag == "" {
			t.Fatalf("write part %d: %d %v", i, n, err)
		}
	}

	// Resume from the upload ID as a caller would after restarting.
	reopened, err := store.Stat(path, pairs.WithMultipartID(o.MustGetMultipartID()))
	if err != nil {
		t.Fatal(err)
	}
	it, err := store.ListMultipart(reopened)
	if err != nil {
		t.Fatal(err)
	}
	var parts []*types.Part
	for {
		p, err := it.Next()
		if errors.Is(err, types.IterateDone) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, p)
	}
	if len(parts) != 2 || parts[0].Size != boundary || parts[1].Size != 4 {
		t.Fatal("missing or incorrect parts")
	}
	if err := store.CompleteMultipartWithContext(t.Context(), o, []*types.Part{parts[1], parts[0]}); err != nil {
		t.Fatal(err)
	}
	if !o.Mode.IsRead() || o.Mode.IsPart() {
		t.Fatal("completed object is not readable")
	}

	// Aborting a new upload twice must preserve the completed object.
	other := start()
	id := pairs.WithMultipartID(other.MustGetMultipartID())
	for i := 0; i < 2; i++ {
		if err := store.Delete(path, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Stat(path, id); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("aborted upload: %v", err)
	}
	var dst bytes.Buffer
	n, err := store.ReadWithContext(t.Context(), path, &dst, pairs.WithOffset(boundary-2), pairs.WithSize(5))
	if err != nil || n != 5 || dst.String() != "aatai" {
		t.Fatalf("range across part boundary: %q, %v", dst.String(), err)
	}
}
