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
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

// TestMultipartHTTPSigner exercises one upload from initiation through publication.
// Use the adapter to discover IDs and ETags without assuming a response format.
func TestMultipartHTTPSigner(t *testing.T, store types.Storager) {
	t.Helper()
	const ttl = time.Minute
	key := uuid.NewString()
	req, err := store.QuerySignHTTPCreateMultipart(key, ttl)
	require.NoError(t, err)
	sendSigned(t, req, http.StatusOK, http.StatusCreated)

	uploads, err := store.List(key, pairs.WithListMode(types.ListModePart))
	require.NoError(t, err)
	o, err := uploads.Next()
	require.NoError(t, err)
	require.Equal(t, key, o.Path)
	id, ok := o.GetMultipartID()
	require.True(t, ok)
	require.NotEmpty(t, id)
	t.Cleanup(func() {
		require.NoError(t, store.Delete(key, pairs.WithMultipartID(id)))
	})
	const data = "signed multipart data"
	req, err = store.QuerySignHTTPWriteMultipart(o, int64(len(data)), 0, ttl)
	require.NoError(t, err)
	require.Equal(t, int64(len(data)), req.ContentLength)
	req.Body = io.NopCloser(bytes.NewBufferString(data))
	sendSigned(t, req, http.StatusOK, http.StatusCreated)

	req, err = store.QuerySignHTTPListMultipart(o, ttl)
	require.NoError(t, err)
	listing := sendSigned(t, req, http.StatusOK)
	parts, err := store.ListMultipart(o)
	require.NoError(t, err)
	part, err := parts.Next()
	require.NoError(t, err)
	require.Equal(t, 0, part.Index)
	require.Equal(t, int64(len(data)), part.Size)
	require.NotEmpty(t, part.ETag)
	require.Contains(t, string(listing), strings.Trim(part.ETag, `"`))

	req, err = store.QuerySignHTTPCompleteMultipart(o, []*types.Part{part}, ttl)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Delete(key)) })
	sendSigned(t, req, http.StatusOK, http.StatusCreated)
	// A service may return 200 before it finishes processing the completion XML.
	published, err := store.Stat(key)
	require.NoError(t, err)
	require.True(t, published.Mode.IsRead())
	require.False(t, published.Mode.IsPart())
	var got bytes.Buffer
	_, err = store.Read(key, &got)
	require.NoError(t, err)
	require.Equal(t, data, got.String())
}
