package fs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

func TestResumeDirectory(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "nested")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 380; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("entry-%03d", i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := NewStorager(pairs.WithWorkDir(root))
	if err != nil {
		t.Fatal(err)
	}
	list := func(token string) (paths, tokens []string) {
		t.Helper()
		it, err := s.List("nested/", pairs.WithContinuationToken(token))
		if err != nil {
			t.Fatal(err)
		}
		for {
			o, err := it.Next()
			if errors.Is(err, types.IterateDone) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			paths = append(paths, o.Path)
			tokens = append(tokens, it.ContinuationToken())
		}
		if it.ContinuationToken() != "" {
			t.Error("exhausted iterator retained a token")
		}
		return
	}
	paths, tokens := list("")
	if len(paths) != 380 {
		t.Fatalf("empty token: got %d files", len(paths))
	}
	for _, i := range []int{0, 35, 260, 378} {
		if tokens[i] != paths[i] {
			t.Fatalf("token %q for %q", tokens[i], paths[i])
		}
		got, _ := list(tokens[i])
		if !slices.Equal(got, paths[i+1:]) {
			t.Fatalf("resumed after %d: got %d objects", i, len(got))
		}
	}
}
