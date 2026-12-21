// Copyright The go-storage Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package tests

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/rgglez/go-storage/services/cephfs"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func mount(t *testing.T) string {
	t.Helper()
	if os.Getenv("STORAGE_CEPHFS_INTEGRATION_TEST") != "on" {
		t.Skip("set STORAGE_CEPHFS_INTEGRATION_TEST=on to test a CephFS mount")
	}
	dir := os.Getenv("STORAGE_CEPHFS_WORK_DIR")
	if dir == "" {
		t.Fatal("STORAGE_CEPHFS_WORK_DIR is required")
	}
	s, err := cephfs.NewStorager(pairs.WithWorkDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.(io.Closer).Close(); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestMountedDirectory(t *testing.T) {
	dir := mount(t)
	fromMap, err := services.NewStoragerFromMap(cephfs.Type, map[string]interface{}{"work_dir": dir})
	if err != nil {
		t.Fatal(err)
	}
	defer fromMap.(io.Closer).Close()
	fromString, err := services.NewStoragerFromString("cephfs://" + dir)
	if err != nil {
		t.Fatal(err)
	}
	defer fromString.(io.Closer).Close()
	want := strings.TrimSuffix(filepath.Clean(dir), "/") + "/"
	require.Equal(t, want, fromMap.Metadata().WorkDir)
	require.Equal(t, want, fromString.Metadata().WorkDir)
}

func setupTest(t *testing.T) types.Storager {
	t.Helper()
	// Check the mount before creating anything. Each suite owns just this subtree.
	dir, err := os.MkdirTemp(mount(t), "go-storage-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	s, err := cephfs.NewStorager(pairs.WithWorkDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.(io.Closer).Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func TestStorage(t *testing.T) { tests.TestStorager(t, setupTest(t)) }
func TestAppend(t *testing.T)  { tests.TestAppender(t, setupTest(t)) }
func TestDir(t *testing.T)     { tests.TestDirer(t, setupTest(t)) }
func TestCopy(t *testing.T) {
	s := setupTest(t)
	tests.TestCopier(t, s)
	tests.TestCopierWithDir(t, s)
}
func TestMove(t *testing.T) {
	s := setupTest(t)
	tests.TestMover(t, s)
	tests.TestMoverWithDir(t, s)
}
func TestLinker(t *testing.T) { tests.TestLinker(t, setupTest(t)) }

// Verify the mounted files independently of the adapter's read path.
func TestMountedReplacement(t *testing.T) {
	s := setupTest(t)
	dir := s.Metadata().WorkDir
	_, err := s.Write("a", strings.NewReader("original"), 8)
	require.NoError(t, err)
	_, err = s.Write("a", strings.NewReader("short"), 8)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	data, err := os.ReadFile(filepath.Join(dir, "a"))
	require.NoError(t, err)
	require.Equal(t, "original", string(data))
	_, err = s.CreateLink("b", "a")
	require.NoError(t, err)
	it, err := s.List("")
	require.NoError(t, err)
	first, err := it.Next()
	require.NoError(t, err)
	require.Equal(t, "a", first.Path)
	it, err = s.List("", pairs.WithContinuationToken(it.ContinuationToken()))
	require.NoError(t, err)
	second, err := it.Next()
	require.NoError(t, err)
	require.Equal(t, "b", second.Path)
	_, err = it.Next()
	require.ErrorIs(t, err, types.IterateDone)
}
