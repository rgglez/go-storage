// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package tests

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

// SignedQuery describes services whose SDK encodes expiry as a Unix timestamp.
type SignedQuery struct {
	Signature, Expires, UploadID, PartNumber string
	FirstPart                                int
}

// TestSignedRequests sends SDK requests to a local HTTP receiver. Use synthetic
// credentials and an HTTP endpoint. Only the provider can validate the signature.
func TestSignedRequests(t *testing.T, store types.Storager, fields SignedQuery) []byte {
	t.Helper()
	const key = "signed +ñ.txt"
	const id = "upload-123"
	const ttl = time.Minute
	start := time.Now()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Received-Md5", r.Header.Get("Content-MD5"))
		_, _ = io.Copy(w, r.Body)
	}))
	defer server.Close()
	transport := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, Timeout: 5 * time.Second}
	check := func(r *http.Request, err error, method, upload string) []byte {
		t.Helper()
		require.NoError(t, err)
		require.Equal(t, method, r.Method)
		require.True(t, strings.HasSuffix(r.URL.Path, "/work/"+key), r.URL.Path)
		q := r.URL.Query()
		require.Equal(t, upload, q.Get(fields.UploadID))
		require.NotEmpty(t, q.Get(fields.Signature))
		expiry, err := strconv.ParseInt(q.Get(fields.Expires), 10, 64)
		require.NoError(t, err)
		require.GreaterOrEqual(t, expiry, start.Add(ttl).Unix())
		require.LessOrEqual(t, expiry, time.Now().Add(ttl).Unix())
		resp, err := client.Do(r)
		if err != nil {
			t.Fatalf("could not replay signed %s locally", method)
		}
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, r.Header.Get("Content-MD5"), resp.Header.Get("X-Received-Md5"))
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return body
	}
	o := store.Create(key, pairs.WithMultipartID(id))
	r, err := store.QuerySignHTTPCreateMultipart(key, ttl)
	check(r, err, "POST", "")
	require.True(t, r.URL.Query().Has("uploads"))
	const checksum = "jXd/OF09/siBXSD3SWAm3A=="
	r, err = store.QuerySignHTTPWriteMultipart(o, 4, 0, ttl, pairs.WithContentMd5(checksum))
	require.NoError(t, err)
	require.Equal(t, int64(4), r.ContentLength)
	require.Equal(t, checksum, r.Header.Get("Content-MD5"))
	require.Equal(t, strconv.Itoa(fields.FirstPart), r.URL.Query().Get(fields.PartNumber))
	r.Body = io.NopCloser(bytes.NewBufferString("data"))
	require.Equal(t, "data", string(check(r, nil, "PUT", id)))
	r, err = store.QuerySignHTTPListMultipart(o, ttl)
	check(r, err, "GET", id)
	r, err = store.QuerySignHTTPCompleteMultipart(o, []*types.Part{{Index: 0, Size: 4, ETag: "tag"}}, ttl)
	body := check(r, err, "POST", id)
	require.True(t, o.Mode.IsPart())
	r, err = store.QuerySignHTTPDelete(key, ttl, pairs.WithMultipartID(id))
	check(r, err, "DELETE", id)
	r, err = store.QuerySignHTTPDelete(key, ttl)
	check(r, err, "DELETE", "")
	_, err = store.QuerySignHTTPDelete(key, ttl, pairs.WithMultipartID(""))
	require.Error(t, err)
	_, err = store.QuerySignHTTPListMultipart(nil, ttl)
	require.Error(t, err)
	_, err = store.QuerySignHTTPCompleteMultipart(o, []*types.Part{nil}, ttl)
	require.Error(t, err)
	_, err = store.QuerySignHTTPWriteMultipart(o, 4, -1, ttl)
	require.Error(t, err)
	_, err = store.QuerySignHTTPCreateMultipart(key, -time.Second)
	require.Error(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = store.QuerySignHTTPCreateMultipartWithContext(ctx, key, ttl)
	require.ErrorIs(t, err, context.Canceled)
	return body
}
