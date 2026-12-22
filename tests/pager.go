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
	"bytes"
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

// TestPager creates a three-page object and verifies nonsequential writes,
// overwriting one page, and reading across an untouched region.
func TestPager(t *testing.T, store types.Storager, pageSize int64) {
	t.Helper()
	require.Positive(t, pageSize)
	name := uuid.NewString()
	ctx := context.Background()
	o, err := store.CreatePageWithContext(ctx, name, pairs.WithSize(3*pageSize))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Delete(name)) })
	require.NotNil(t, o)
	require.True(t, o.Mode.IsPage())
	require.Equal(t, name, o.Path)
	want := make([]byte, 3*pageSize)
	for i, offset := range []int64{2 * pageSize, 0, 2 * pageSize} {
		data := bytes.Repeat([]byte{byte(i + 1)}, int(pageSize))
		n, err := store.WritePageWithContext(ctx, o, bytes.NewReader(data), pageSize, offset)
		require.NoError(t, err)
		require.Equal(t, pageSize, n)
		copy(want[offset:], data)
	}
	var buf bytes.Buffer
	n, err := store.Read(name, &buf)
	require.NoError(t, err)
	require.Equal(t, 3*pageSize, n)
	require.Equal(t, want, buf.Bytes())
	buf.Reset()
	_, err = store.Read(name, &buf, pairs.WithOffset(pageSize-1), pairs.WithSize(pageSize+2))
	require.NoError(t, err)
	require.Equal(t, want[pageSize-1:2*pageSize+1], buf.Bytes())
}
