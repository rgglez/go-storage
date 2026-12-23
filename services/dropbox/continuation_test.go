// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package dropbox

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// TestResumeListing uses a small first page to exercise a real Dropbox
// cursor without creating hundreds of files in the contributor's account.
func TestResumeListing(t *testing.T) {
	if os.Getenv("STORAGE_DROPBOX_INTEGRATION_TEST") != "on" {
		t.Skip("set STORAGE_DROPBOX_INTEGRATION_TEST=on to test Dropbox cursors")
	}
	dir := "/" + uuid.NewString()
	t.Logf("Dropbox test directory: %s", dir)
	store, err := NewStorager(pairs.WithCredential(os.Getenv("STORAGE_DROPBOX_CREDENTIAL")), pairs.WithWorkDir(dir+"/"))
	if err != nil {
		t.Fatal(err)
	}
	s := store.(*Storage)
	t.Cleanup(func() {
		if err := s.Delete(dir); err != nil {
			t.Errorf("cleanup: %v", err)
			return
		}
		if _, err := s.Stat(dir); !errors.Is(err, services.ErrObjectNotExist) {
			t.Errorf("expected test directory to be absent after cleanup: %v", err)
		}
	})

	for _, name := range []string{"a", "b", "c", "d", "nested/a"} {
		if _, err := s.Write("folder/"+name, strings.NewReader(name), int64(len(name))); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []types.ListMode{types.ListModeDir, types.ListModePrefix} {
		t.Run(mode.String(), func(t *testing.T) {
			opt := pairs.WithListMode(mode)
			it, err := s.List("folder", opt)
			if err != nil {
				t.Fatal(err)
			}
			want := make(map[string]string)
			for {
				o, err := it.Next()
				if errors.Is(err, types.IterateDone) {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if o.ID == "" || want[o.Path] != "" {
					t.Fatalf("missing ID or duplicate path %q", o.Path)
				}
				if o.Mode.IsDir() != strings.HasSuffix(o.Path, "/") {
					t.Fatalf("unexpected mode for %q", o.Path)
				}
				want[o.Path] = o.ID
			}
			names := []string{"a", "b", "c", "d", "nested/"}
			if mode.IsPrefix() {
				// Recursive Dropbox responses also include the queried folder.
				names = append(names, "", "nested/a")
			}
			for _, name := range names {
				if want["folder/"+name] == "" {
					t.Fatalf("missing entry %q", name)
				}
			}
			if len(want) != len(names) {
				t.Fatalf("got %d entries, want %d", len(want), len(names))
			}
			// Only the initial ListFolder request takes a limit. Dropbox
			// determines the size of subsequent ListFolderContinue pages.
			it = types.NewObjectIterator(t.Context(), s.nextObjectPage, &objectPageStatus{
				limit: 2, path: s.getAbsPath("folder"), recursive: mode.IsPrefix(),
			})
			resumes := 0
			for {
				o, err := it.Next()
				if errors.Is(err, types.IterateDone) {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if id, ok := want[o.Path]; !ok || id != o.ID {
					t.Fatalf("unexpected path or changed ID for %q", o.Path)
				}
				delete(want, o.Path)
				if token := it.ContinuationToken(); token != "" {
					resumes++
					it, err = s.List("folder", opt, pairs.WithContinuationToken(token))
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			if resumes == 0 || len(want) != 0 {
				t.Fatalf("resumed %d times, missing %d entries", resumes, len(want))
			}
			t.Logf("verified %d paths and IDs across %d resumptions", len(names), resumes)
		})
	}
}
