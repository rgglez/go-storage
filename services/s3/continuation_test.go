package s3

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/rgglez/go-storage/v5/pairs"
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

func TestResumeObjectPage(t *testing.T) {
	for _, mode := range []types.ListMode{types.ListModeDir, types.ListModePrefix} {
		calls := 0
		s := listFixture(t, func(r *http.Request) string {
			calls++
			q := r.URL.Query()
			if q.Get("prefix") != "data/" || q.Has("delimiter") != mode.IsDir() {
				t.Fatalf("wrong scope: %v", q)
			}
			if calls == 1 {
				if q.Has("continuation-token") {
					t.Fatal("initial request sent a token")
				}
				return `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>a+/=</NextContinuationToken><Contents><Key>data/a</Key><Size>1</Size></Contents><Contents><Key>data/b</Key><Size>1</Size></Contents></ListBucketResult>`
			}
			if calls > 3 || q.Get("continuation-token") != "a+/=" {
				t.Fatal("missing page marker")
			}
			return `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>data/c</Key><Size>1</Size></Contents></ListBucketResult>`
		})
		s.(*Storage).workDir = "/data/"
		it, err := s.List("", pairs.WithListMode(mode))
		if err != nil || it.ContinuationToken() != "" {
			t.Fatalf("initial state: %v", err)
		}
		for _, want := range []string{"a", "b"} {
			o, err := it.Next()
			if err != nil || o.Path != want || (it.ContinuationToken() != "") != (want == "b") {
				t.Fatalf("wrong checkpoint at %s: %v", want, err)
			}
		}
		resumed, err := s.List("", pairs.WithListMode(mode), pairs.WithContinuationToken(it.ContinuationToken()))
		if err != nil {
			t.Fatal(err)
		}
		for _, next := range []*types.ObjectIterator{it, resumed} {
			if o, err := next.Next(); err != nil || o.Path != "c" || next.ContinuationToken() != "" {
				t.Fatalf("last page: %v", err)
			}
			if _, err := next.Next(); err != types.IterateDone {
				t.Fatal(err)
			}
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

func TestResumeUploads(t *testing.T) {
	calls := 0
	s := listFixture(t, func(r *http.Request) string {
		calls++
		if calls == 1 {
			return `<ListMultipartUploadsResult><IsTruncated>true</IsTruncated><NextKeyMarker>a &amp;+%</NextKeyMarker><NextUploadIdMarker>id+/=</NextUploadIdMarker><Upload><Key>a &amp;+%</Key><UploadId>id+/=</UploadId></Upload></ListMultipartUploadsResult>`
		}
		if calls != 2 || r.URL.Query().Get("key-marker") != "a &+%" || r.URL.Query().Get("upload-id-marker") != "id+/=" {
			t.Fatal("lost multipart markers")
		}
		return `<ListMultipartUploadsResult><Upload><Key>a &amp;+%</Key><UploadId>second</UploadId></Upload></ListMultipartUploadsResult>`
	})
	mode := pairs.WithListMode(types.ListModePart)
	it, err := s.List("", mode)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := it.Next(); err != nil || it.ContinuationToken() == "" {
		t.Fatalf("missing upload checkpoint: %v", err)
	}
	resumed, err := s.List("", mode, pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	if o, err := resumed.Next(); err != nil || o.MustGetMultipartID() != "second" || resumed.ContinuationToken() != "" {
		t.Fatalf("second upload: %v", err)
	}
	for _, bad := range []string{"key", "&id", "a&%x", "%x&b", "a&b&c"} {
		if _, err := s.List("", mode, pairs.WithContinuationToken(bad)); !errors.Is(err, types.ErrInvalidContinuationToken) {
			t.Errorf("invalid upload token %q: %v", bad, err)
		}
	}
}

func TestResumeParts(t *testing.T) {
	calls := 0
	s := listFixture(t, func(r *http.Request) string {
		calls++
		if calls == 1 {
			return `<ListPartsResult><IsTruncated>true</IsTruncated><NextPartNumberMarker>2</NextPartNumberMarker><Part><PartNumber>2</PartNumber><Size>3</Size></Part></ListPartsResult>`
		}
		if calls != 2 || r.URL.Query().Get("part-number-marker") != "2" || r.URL.Query().Get("uploadId") != "upload" {
			t.Fatal("lost part marker or upload ID")
		}
		return `<ListPartsResult><Part><PartNumber>3</PartNumber><Size>4</Size></Part></ListPartsResult>`
	})
	o := s.Create("key", pairs.WithMultipartID("upload"))
	it, err := s.ListMultipart(o)
	if err != nil {
		t.Fatal(err)
	}
	if part, err := it.Next(); err != nil || part.Index != 1 || it.ContinuationToken() == "" {
		t.Fatalf("missing part checkpoint: %v", err)
	}
	resumed, err := s.ListMultipart(o, pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	if part, err := resumed.Next(); err != nil || part.Index != 2 || resumed.ContinuationToken() != "" {
		t.Fatalf("second page: %v", err)
	}
	for _, bad := range []string{"0", "no", "-1", "10000"} {
		if _, err := s.ListMultipart(o, pairs.WithContinuationToken(bad)); !errors.Is(err, types.ErrInvalidContinuationToken) {
			t.Errorf("invalid part token %q: %v", bad, err)
		}
	}
}
