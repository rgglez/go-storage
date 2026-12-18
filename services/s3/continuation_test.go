package s3

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

type listClient func(*http.Request) string

func (fn listClient) Do(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/xml"}}, Request: r, Body: io.NopCloser(strings.NewReader(fn(r)))}, nil
}

func listFixture(t *testing.T, fn listClient) types.Storager {
	t.Helper()
	isolateAWSConfig(t)
	store, err := NewStorager(pairs.WithName("test-bucket"), pairs.WithCredential("hmac:test:fake"), pairs.WithLocation("us-east-1"))
	if err != nil {
		t.Fatal(err)
	}
	st := store.(*Storage)
	opts := st.service.Options()
	opts.HTTPClient = fn
	st.service = s3.New(opts)
	return store
}

func TestInternalPageTokens(t *testing.T) {
	for _, mode := range []types.ListMode{types.ListModeDir, types.ListModePrefix} {
		calls := 0
		s := listFixture(t, func(r *http.Request) string {
			calls++
			if calls == 1 {
				return `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>more</NextContinuationToken><Contents><Key>a</Key><Size>1</Size></Contents></ListBucketResult>`
			}
			if calls > 2 || r.URL.Query().Get("continuation-token") != "more" {
				t.Fatal("missing internal page marker")
			}
			return `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>b</Key><Size>1</Size></Contents></ListBucketResult>`
		})
		it, err := s.List("", pairs.WithListMode(mode))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"a", "b"} {
			o, err := it.Next()
			if err != nil || o.Path != want || it.ContinuationToken() != "" {
				t.Fatalf("internal marker exposed or wrong object %s: %v", want, err)
			}
		}
		if _, err = it.Next(); err != types.IterateDone {
			t.Fatal(err)
		}
		if _, err = s.List("", pairs.WithContinuationToken("more")); !errors.Is(err, services.ErrCapabilityInsufficient) {
			t.Fatal("accepted unsupported continuation")
		}
	}
}

func TestMissingPageMarker(t *testing.T) {
	s := listFixture(t, func(r *http.Request) string {
		return `<ListBucketResult><IsTruncated>true</IsTruncated><Contents><Key>a</Key><Size>1</Size></Contents></ListBucketResult>`
	})
	it, err := s.List("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := it.Next(); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("missing marker: %v", err)
	}
}

func TestNextUploadMarkers(t *testing.T) {
	calls := 0
	s := listFixture(t, func(r *http.Request) string {
		calls++
		if calls == 1 {
			return `<ListMultipartUploadsResult><IsTruncated>true</IsTruncated><NextKeyMarker>key</NextKeyMarker><NextUploadIdMarker>id</NextUploadIdMarker></ListMultipartUploadsResult>`
		}
		if calls != 2 || r.URL.Query().Get("key-marker") != "key" || r.URL.Query().Get("upload-id-marker") != "id" {
			t.Fatal("wrong multipart markers")
		}
		return `<ListMultipartUploadsResult><IsTruncated>false</IsTruncated><Upload><Key>b</Key><UploadId>last</UploadId></Upload></ListMultipartUploadsResult>`
	})
	it, err := s.List("", pairs.WithListMode(types.ListModePart))
	if err != nil {
		t.Fatal(err)
	}
	o, err := it.Next()
	if err != nil || o.Path != "b" || it.ContinuationToken() != "" {
		t.Fatalf("multipart listing: %v", err)
	}
}
