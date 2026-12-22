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
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/rgglez/go-storage/v5/types"
)

// TestBlocker exercises named blocks, replacement, listing and ordered publication.
func TestBlocker(t *testing.T, store types.Storager) {
	t.Helper()
	name := uuid.NewString()
	ctx := context.Background()
	o, err := store.CreateBlockWithContext(ctx, name)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Delete(name)) })
	require.NotNil(t, o)
	require.True(t, o.Mode.IsBlock())
	require.Equal(t, name, o.Path)
	for _, part := range []struct{ id, body string }{{"first", "old"}, {"other", "world"}, {"first", "hello "}} {
		n, err := store.WriteBlockWithContext(ctx, o, strings.NewReader(part.body), int64(len(part.body)), part.id)
		require.NoError(t, err)
		require.Equal(t, int64(len(part.body)), n)
	}
	it, err := store.ListBlockWithContext(ctx, o)
	require.NoError(t, err)
	var blocks []types.Block
	for {
		b, err := it.Next()
		if errors.Is(err, types.IterateDone) {
			break
		}
		require.NoError(t, err)
		require.NotNil(t, b)
		blocks = append(blocks, *b)
	}
	require.ElementsMatch(t, []types.Block{{ID: "first", Size: 6}, {ID: "other", Size: 5}}, blocks)
	require.NoError(t, store.CombineBlockWithContext(ctx, o, []string{"other", "first"}))
	var buf bytes.Buffer
	n, err := store.Read(name, &buf)
	require.NoError(t, err)
	require.Equal(t, int64(11), n)
	require.Equal(t, "worldhello ", buf.String())
}
