package azblob

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Azure/azure-pipeline-go/pipeline"
	"github.com/google/uuid"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
	"github.com/stretchr/testify/require"
)

func TestResumeContainers(t *testing.T) {
	svc, err := NewServicer(pairs.WithEndpoint("http:127.0.0.1:1"), pairs.WithCredential("hmac:test:dGVzdA=="))
	require.NoError(t, err)
	s := svc.(*Service)
	s.service = s.service.WithPipeline(fakePipeline(func(_ context.Context, r pipeline.Request) (pipeline.Response, error) {
		q := r.URL.Query()
		require.Equal(t, "list", q.Get("comp"))
		name, next := "first", "page+/="
		if q.Has("marker") {
			require.Equal(t, next, q.Get("marker"))
			name, next = "second", ""
		}
		return response(200, http.Header{}, "<EnumerationResults><Containers><Container><Name>"+name+"</Name></Container></Containers><NextMarker>"+next+"</NextMarker></EnumerationResults>"), nil
	}))
	it, err := svc.List()
	require.NoError(t, err)
	require.Empty(t, it.ContinuationToken())
	item, err := it.Next()
	require.NoError(t, err)
	require.Equal(t, "first", item.Metadata().Name)
	token := it.ContinuationToken()
	require.NotEmpty(t, token)
	it, err = svc.List(pairs.WithContinuationToken(token))
	require.NoError(t, err)
	item, err = it.Next()
	require.NoError(t, err)
	require.Equal(t, "second", item.Metadata().Name)
	require.Empty(t, it.ContinuationToken())
	_, err = it.Next()
	require.ErrorIs(t, err, types.IterateDone)
}

func TestResumeFilteredUploads(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	s := fakeStore(func(_ context.Context, r pipeline.Request) (pipeline.Response, error) {
		q := r.URL.Query()
		// An unrelated staging key can share the prefix sent to the service.
		key, id, next := "work/dir/file", first, "filtered"
		switch q.Get("marker") {
		case "":
		case "filtered":
			key, id, next = "work/dis-old", second, "last"
		case "last":
			id, next = second, ""
		default:
			t.Fatalf("unexpected marker %q", q.Get("marker"))
		}
		name, err := stagingKey(key, id)
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(name, q.Get("prefix")))
		return response(200, http.Header{}, "<EnumerationResults><Blobs><Blob><Name>"+name+"</Name></Blob></Blobs><NextMarker>"+next+"</NextMarker></EnumerationResults>"), nil
	})
	mode := pairs.WithListMode(types.ListModePart)
	it, err := s.List("dir", mode)
	require.NoError(t, err)
	o, err := it.Next()
	require.NoError(t, err)
	require.Equal(t, first, o.MustGetMultipartID())
	token := it.ContinuationToken()
	require.NotEmpty(t, token)
	it, err = s.List("dir", mode, pairs.WithContinuationToken(token))
	require.NoError(t, err)
	o, err = it.Next()
	require.NoError(t, err)
	require.Equal(t, second, o.MustGetMultipartID())
	require.Equal(t, "dir/file", o.Path)
	require.Empty(t, it.ContinuationToken())
	_, err = it.Next()
	require.ErrorIs(t, err, types.IterateDone)
}

func TestRepeatedBlobMarker(t *testing.T) {
	s := fakeStore(func(_ context.Context, r pipeline.Request) (pipeline.Response, error) {
		return response(200, http.Header{}, "<EnumerationResults><NextMarker>same</NextMarker></EnumerationResults>"), nil
	})
	it, err := s.List("", pairs.WithContinuationToken("same"))
	require.NoError(t, err)
	_, err = it.Next()
	require.ErrorIs(t, err, io.ErrNoProgress)
}
