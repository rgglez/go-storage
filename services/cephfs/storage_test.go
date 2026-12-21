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
package cephfs

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func TestInvalidConfiguration(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	for _, opts := range [][]types.Pair{
		nil,
		{pairs.WithWorkDir("relative")},
		{pairs.WithWorkDir(missing)},
		{pairs.WithWorkDir(dir + "/../")},
		{pairs.WithWorkDir(dir), pairs.WithEndpoint("tcp:example.invalid:6789")},
		{pairs.WithWorkDir(dir), pairs.WithCredential("hmac:user:secret")},
	} {
		store, err := NewStorager(opts...)
		require.Nil(t, store)
		require.ErrorAs(t, err, &services.InitError{})
		require.NotContains(t, err.Error(), "secret")
	}
	_, err := os.Stat(missing)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestRejectLocalDirectory(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("kernel mount check requires Linux")
	}
	store, err := NewStorager(pairs.WithWorkDir(t.TempDir()))
	require.Nil(t, store)
	require.ErrorIs(t, err, services.ErrRestrictionDissatisfied)
}

// Exercise file operations offline without weakening the public mount check.
func localStorage(t *testing.T) *Storage {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)
	s := (&Factory{}).storageAt(root)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s
}

func TestConfinement(t *testing.T) {
	s := localStorage(t)
	outside := t.TempDir()
	file := filepath.Join(outside, "file")
	require.NoError(t, os.WriteFile(file, []byte("original"), 0600))
	require.NoError(t, s.root.Symlink(outside, "external"))
	for _, path := range []string{file, "../file", "nested/../../file", "external/file", "..\\file"} {
		_, err := s.Write(path, nil, 0)
		require.Error(t, err, path)
		_, err = s.Read(path, io.Discard)
		require.Error(t, err, path)
		require.Error(t, s.Delete(path), path)
	}
	_, err := s.CreateLink("link", file)
	require.Error(t, err)
	require.Error(t, s.Delete("."))
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	require.Equal(t, "original", string(data))
}

func TestWriteFailurePreservesDestination(t *testing.T) {
	s := localStorage(t)
	_, err := s.Write("file", strings.NewReader("old"), 3)
	require.NoError(t, err)
	_, err = s.Write("file", strings.NewReader("a"), 2)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err = s.WriteWithContext(ctx, "file", strings.NewReader("new"), 3, pairs.WithIoCallback(func([]byte) { cancel() }))
	require.ErrorIs(t, err, context.Canceled)
	data, err := s.root.ReadFile("file")
	require.NoError(t, err)
	require.Equal(t, "old", string(data))
	entries, err := os.ReadDir(s.workDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestReadAndLink(t *testing.T) {
	s := localStorage(t)
	_, err := s.Write("file", strings.NewReader("abcdef"), 6)
	require.NoError(t, err)
	_, err = s.CreateLink("dir/link", "file")
	require.NoError(t, err)
	var buf strings.Builder
	_, err = s.Read("dir/link", &buf, pairs.WithOffset(2), pairs.WithSize(3))
	require.NoError(t, err)
	require.Equal(t, "cde", buf.String())
	for _, option := range []types.Pair{pairs.WithOffset(-1), pairs.WithSize(-1)} {
		_, err = s.Read("file", io.Discard, option)
		require.ErrorIs(t, err, services.ErrRestrictionDissatisfied)
	}
	_, err = s.Stat("missing")
	require.ErrorIs(t, err, services.ErrObjectNotExist)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.ErrorIs(t, s.Delete("file", pairs.WithObjectMode(types.ModeDir)), services.ErrObjectModeInvalid)
}

func TestListResume(t *testing.T) {
	s := localStorage(t)
	for _, path := range []string{"b", "a", "c/nested"} {
		_, err := s.Write(path, nil, 0)
		require.NoError(t, err)
	}
	it, err := s.List("")
	require.NoError(t, err)
	first, err := it.Next()
	require.NoError(t, err)
	require.Equal(t, "a", first.Path)
	it, err = s.List("", pairs.WithContinuationToken(it.ContinuationToken()))
	require.NoError(t, err)
	for _, want := range []string{"b", "c"} {
		o, err := it.Next()
		require.NoError(t, err)
		require.Equal(t, want, o.Path)
	}
	_, err = it.Next()
	require.ErrorIs(t, err, types.IterateDone)
	it, err = s.List("", pairs.WithContinuationToken("absent"))
	require.NoError(t, err)
	_, err = it.Next()
	require.ErrorIs(t, err, types.ErrInvalidContinuationToken)
	_, err = s.List("", pairs.WithListMode(types.ListModePrefix))
	require.ErrorIs(t, err, services.ErrListModeInvalid)
}

func TestAppendOffset(t *testing.T) {
	s := localStorage(t)
	o, err := s.CreateAppend("file")
	require.NoError(t, err)
	n, err := s.WriteAppend(o, strings.NewReader("abc"), 4)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.Equal(t, int64(3), n)
	require.Equal(t, n, o.MustGetAppendOffset())
	require.NoError(t, s.CommitAppend(o))
	require.ErrorIs(t, s.CommitAppend(o), services.ErrObjectModeInvalid)
	require.ErrorIs(t, s.CommitAppend(nil), services.ErrObjectModeInvalid)
	o, err = s.CreateAppend("file")
	require.NoError(t, err)
	_, err = s.Write("file", strings.NewReader("new"), 3)
	require.NoError(t, err)
	_, err = s.WriteAppend(o, strings.NewReader("x"), 1)
	require.ErrorIs(t, err, services.ErrRestrictionDissatisfied)
}

func TestCreateHandle(t *testing.T) {
	s := localStorage(t)
	o := s.Create("pending")
	require.NotNil(t, o)
	require.Equal(t, "pending", o.Path)
	require.Equal(t, filepath.Join(s.workDir, "pending"), o.ID)
	_, err := s.Stat("pending")
	require.ErrorIs(t, err, services.ErrObjectNotExist)
	require.Nil(t, s.Create("../outside"))
	_, err = s.Write("pending", nil, 0, pairs.WithOffset(3))
	require.ErrorIs(t, err, services.ErrCapabilityInsufficient)
}
