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
package azblob

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"

	"github.com/Azure/azure-pipeline-go/pipeline"
	"github.com/Azure/azure-storage-blob-go/azblob"
	"github.com/stretchr/testify/require"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func TestBlockPageValidation(t *testing.T) {
	s := fakeStore(func(_ context.Context, r pipeline.Request) (pipeline.Response, error) {
		t.Fatalf("invalid call sent %s %s", r.Method, r.URL.Path)
		return nil, nil
	})
	invalid := services.ErrRestrictionDissatisfied
	for _, path := range []string{"", "/", "/" + stagingPrefix + "other"} {
		_, err := s.CreateBlock(path)
		require.ErrorIs(t, err, invalid)
		_, err = s.CreatePage(path, pairs.WithSize(512))
		require.ErrorIs(t, err, invalid)
	}
	block, err := s.CreateBlock("object")
	require.NoError(t, err)
	page := types.NewObject(s, true).SetContentLength(1024)
	page.Mode, page.Path, page.ID = types.ModePage, "object", "work/object"
	for _, bad := range []*types.Object{nil, page} {
		_, err = s.ListBlock(bad)
		require.ErrorIs(t, err, services.ErrObjectModeInvalid)
		_, err = s.WriteBlock(bad, nil, 0, "a")
		require.ErrorIs(t, err, services.ErrObjectModeInvalid)
		require.ErrorIs(t, s.CombineBlock(bad, []string{"a"}), services.ErrObjectModeInvalid)
	}
	for _, bad := range []*types.Object{nil, block} {
		_, err = s.WritePage(bad, nil, 512, 0)
		require.ErrorIs(t, err, services.ErrObjectModeInvalid)
	}
	for _, id := range []string{"", strings.Repeat("a", 65)} {
		_, err = s.WriteBlock(block, strings.NewReader("x"), 1, id)
		require.ErrorIs(t, err, invalid)
	}
	for _, ids := range [][]string{nil, {""}, {"abc", "xy"}, make([]string, azblob.BlockBlobMaxBlocks+1)} {
		require.ErrorIs(t, s.CombineBlock(block, ids), invalid)
	}
	for _, size := range []int64{-1, 1, maxPartSize + 1} {
		_, err = s.WriteBlock(block, nil, size, "a")
		require.ErrorIs(t, err, invalid)
	}
	_, err = s.CreatePage("x")
	require.ErrorIs(t, err, invalid)
	for _, size := range []int64{-512, 0, 511, 513, maxPageBlobSize + 512} {
		_, err = s.CreatePage("x", pairs.WithSize(size))
		require.ErrorIs(t, err, invalid)
	}
	for _, v := range [][2]int64{{-512, 0}, {0, 0}, {511, 0}, {512, -512}, {512, 1}, {512, 1024}, {1024, 512}, {512, math.MaxInt64 - 511}, {azblob.PageBlobMaxUploadPagesBytes + 512, 0}} {
		_, err = s.WritePage(page, strings.NewReader("x"), v[0], v[1])
		require.ErrorIs(t, err, invalid)
	}
	_, err = s.WritePage(page, nil, 512, 0)
	require.ErrorIs(t, err, invalid)
	_, err = s.WriteBlock(block, strings.NewReader("x"), 2, "a")
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	_, err = s.WritePage(page, strings.NewReader("x"), 512, 0)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	_, err = s.WriteBlock(block, nil, 0, "a", pairs.WithContentMd5("bad"))
	require.ErrorIs(t, err, invalid)
	_, err = s.WritePage(page, strings.NewReader("x"), 512, 0, pairs.WithContentMd5("bad"))
	require.ErrorIs(t, err, invalid)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = s.CreateBlockWithContext(ctx, "x")
	require.ErrorIs(t, err, context.Canceled)
	_, err = s.ListBlockWithContext(ctx, block)
	require.ErrorIs(t, err, context.Canceled)
	_, err = s.WriteBlockWithContext(ctx, block, nil, 0, "a")
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, s.CombineBlockWithContext(ctx, block, []string{"a"}), context.Canceled)
	_, err = s.CreatePageWithContext(ctx, "x", pairs.WithSize(512))
	require.ErrorIs(t, err, context.Canceled)
	_, err = s.WritePageWithContext(ctx, page, nil, 512, 0)
	require.ErrorIs(t, err, context.Canceled)
	block.ID = "other"
	require.ErrorIs(t, s.CombineBlock(block, []string{"a"}), invalid)
}

func TestListBlockVersions(t *testing.T) {
	const listing = `<BlockList>
		<CommittedBlocks>
			<Block><Name>Yg==</Name><Size>2</Size></Block>
			<Block><Name>YQ==</Name><Size>1</Size></Block>
		</CommittedBlocks>
		<UncommittedBlocks>
			<Block><Name>YQ==</Name><Size>0</Size></Block>
		</UncommittedBlocks>
	</BlockList>`
	body := listing
	s := fakeStore(func(_ context.Context, r pipeline.Request) (pipeline.Response, error) {
		require.Equal(t, "GET", r.Method)
		require.Equal(t, "all", r.URL.Query().Get("blocklisttype"))
		return response(200, make(http.Header), body), nil
	})
	o, err := s.CreateBlock("file")
	require.NoError(t, err)
	it, err := s.ListBlock(o)
	require.NoError(t, err)
	for _, want := range []types.Block{{ID: "a", Size: 0}, {ID: "b", Size: 2}} {
		b, err := it.Next()
		require.NoError(t, err)
		require.Equal(t, &want, b)
	}
	_, err = it.Next()
	require.ErrorIs(t, err, types.IterateDone)

	// Never expose a partial list when a later block has an invalid ID.
	body = strings.ReplaceAll(listing, "YQ==", "invalid!")
	it, err = s.ListBlock(o)
	require.NoError(t, err)
	b, err := it.Next()
	require.ErrorIs(t, err, services.ErrRestrictionDissatisfied)
	require.Nil(t, b)
}

func TestBlockPageRequests(t *testing.T) {
	const checksum = "1B2M2Y8AsgTpgAmY7PhCfg=="
	calls := 0
	id := strings.Repeat("x", 64)
	s := fakeStore(func(_ context.Context, r pipeline.Request) (pipeline.Response, error) {
		calls++
		require.Equal(t, "PUT", r.Method)
		switch calls {
		case 1:
			require.Equal(t, "/bucket/work/file", r.URL.Path)
			require.Equal(t, "block", r.URL.Query().Get("comp"))
			require.Equal(t, base64.StdEncoding.EncodeToString([]byte(id)), r.URL.Query().Get("blockid"))
			require.Equal(t, checksum, r.Header.Get("Content-MD5"))
		case 2:
			require.Equal(t, "blocklist", r.URL.Query().Get("comp"))
			require.Equal(t, "Cool", r.Header.Get("x-ms-access-tier"))
			require.Equal(t, "text/plain", r.Header.Get("x-ms-blob-content-type"))
		case 3:
			require.Equal(t, "/bucket/work/page", r.URL.Path)
			require.Equal(t, "PageBlob", r.Header.Get("x-ms-blob-type"))
			require.Equal(t, "8796093022208", r.Header.Get("x-ms-blob-content-length"))
		case 4:
			require.Equal(t, "page", r.URL.Query().Get("comp"))
			require.Equal(t, "bytes=512-1023", r.Header.Get("x-ms-range"))
			require.Equal(t, checksum, r.Header.Get("Content-MD5"))
		default:
			t.Fatal("unexpected request")
		}
		return response(201, make(http.Header), ""), nil
	})
	o, err := s.CreateBlock("file")
	require.NoError(t, err)
	count := 0
	cb := pairs.WithIoCallback(func(b []byte) { count += len(b) })
	_, err = s.WriteBlock(o, bytes.NewBufferString("abc"), 2, id, cb, pairs.WithContentMd5(checksum))
	require.NoError(t, err)
	require.Equal(t, 2, count)
	require.NoError(t, s.CombineBlock(o, []string{id}, WithAccessTier("Cool"), pairs.WithContentType("text/plain")))
	o, err = s.CreatePage("page", pairs.WithSize(maxPageBlobSize))
	require.NoError(t, err)
	_, err = s.WritePage(o, bytes.NewBuffer(make([]byte, 513)), 512, 512, cb, pairs.WithContentMd5(checksum))
	require.NoError(t, err)
	require.Equal(t, 514, count)
	require.Equal(t, 4, calls)
}
