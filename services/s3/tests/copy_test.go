package tests

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
)

func TestCopier(t *testing.T) {
	if os.Getenv("STORAGE_S3_INTEGRATION_TEST") != "on" {
		t.Skip("S3 integration disabled")
	}
	store := setupTest(t)
	tests.TestCopier(t, store)
	tests.TestCopierWithVirtualDir(t, store)
}

func TestCopyEscapedKey(t *testing.T) {
	if os.Getenv("STORAGE_S3_INTEGRATION_TEST") != "on" {
		t.Skip("S3 integration disabled")
	}
	store := setupTest(t)
	const src, dst = "source/á +%?#.txt", "target/ñ +%?#.txt"
	if _, err := store.Write(src, strings.NewReader("data"), 4, pairs.WithContentType("text/plain")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, key := range []string{src, dst} {
			if err := store.Delete(key); err != nil {
				t.Error(err)
			}
		}
	})
	if err := store.Copy(src, dst); err != nil {
		t.Fatal(err)
	}
	if err := store.Copy("missing", dst); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("missing source: %v", err)
	}
	for _, key := range []string{src, dst} {
		o, err := store.Stat(key)
		if err != nil {
			t.Fatal(err)
		}
		if ct, ok := o.GetContentType(); !ok || ct != "text/plain" {
			t.Errorf("content type %q", ct)
		}
		var buf bytes.Buffer
		if _, err := store.Read(key, &buf); err != nil || buf.String() != "data" {
			t.Fatalf("unexpected data for %q: %v", key, err)
		}
	}
}
