// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package oss_test

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/rgglez/go-storage/services/oss/v3"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

func listingServer(t *testing.T, reply func(url.Values) string) (types.Servicer, types.Storager) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprint(w, reply(r.URL.Query()))
	}))
	t.Cleanup(srv.Close)
	svc, s, err := oss.New(pairs.WithEndpoint(srv.URL), pairs.WithName("test-bucket"), pairs.WithCredential("hmac:test:fake"), pairs.WithWorkDir("/work/"))
	if err != nil {
		t.Fatal(err)
	}
	return svc, s
}

func TestResumeObjects(t *testing.T) {
	for _, mode := range []types.ListMode{types.ListModePrefix, types.ListModeDir} {
		_, s := listingServer(t, func(q url.Values) string {
			if q.Get("prefix") != "work/sub/" || (q.Get("delimiter") == "/") != mode.IsDir() {
				t.Errorf("scope %v", q)
			}
			switch q.Get("marker") {
			case "":
				return `<ListBucketResult><IsTruncated>true</IsTruncated><NextMarker>work/sub/b%2B%26%25</NextMarker><Contents><Key>work/sub/a</Key></Contents><Contents><Key>work/sub/b%2B%26%25</Key></Contents></ListBucketResult>`
			case "work/sub/b+&%":
				return `<ListBucketResult><IsTruncated>true</IsTruncated><NextMarker>work/sub/gap</NextMarker></ListBucketResult>`
			case "work/sub/gap":
				return `<ListBucketResult><Contents><Key>work/sub/z</Key></Contents></ListBucketResult>`
			default:
				t.Errorf("unexpected marker %v", q)
				return `<ListBucketResult/>`
			}
		})
		m := pairs.WithListMode(mode)
		it, err := s.List("sub/", m)
		if err != nil {
			t.Fatal(err)
		}
		if o, e := it.Next(); e != nil || o.Path != "sub/a" || it.ContinuationToken() != "" {
			t.Fatalf("mid-page: %v", e)
		}
		if o, e := it.Next(); e != nil || o.Path != "sub/b+&%" || it.ContinuationToken() == "" {
			t.Fatalf("missing checkpoint: %v", e)
		}
		resumed, err := s.List("sub/", m, pairs.WithContinuationToken(it.ContinuationToken()))
		if err != nil {
			t.Fatal(err)
		}
		for _, list := range []*types.ObjectIterator{it, resumed} {
			if list == resumed && list.ContinuationToken() != "" {
				t.Fatal("premature checkpoint")
			}
			if o, e := list.Next(); e != nil || o.Path != "sub/z" || list.ContinuationToken() != "" {
				t.Fatalf("last page: %v", e)
			}
			if _, e := list.Next(); !errors.Is(e, types.IterateDone) {
				t.Fatal(e)
			}
		}
	}
}

func TestResumeUploads(t *testing.T) {
	_, s := listingServer(t, func(q url.Values) string {
		if q.Get("max-uploads") != "200" || !q.Has("uploads") || q.Has("max-keys") {
			t.Errorf("upload parameters: %v", q)
		}
		if q.Get("key-marker") == "" {
			return `<ListMultipartUploadsResult><IsTruncated>true</IsTruncated><NextKeyMarker>work/a%26%2B%25</NextKeyMarker><NextUploadIdMarker>id+/=&amp;</NextUploadIdMarker><Upload><Key>work/a%26%2B%25</Key><UploadId>id+/=&amp;</UploadId></Upload></ListMultipartUploadsResult>`
		}
		if q.Get("key-marker") != "work/a&+%" || q.Get("upload-id-marker") != "id+/=&" {
			t.Errorf("markers: %v", q)
		}
		return `<ListMultipartUploadsResult><Upload><Key>work/a%26%2B%25</Key><UploadId>second</UploadId></Upload></ListMultipartUploadsResult>`
	})
	m := pairs.WithListMode(types.ListModePart)
	it, err := s.List("", m)
	if err != nil {
		t.Fatal(err)
	}
	if o, e := it.Next(); e != nil || o.MustGetMultipartID() != "id+/=&" || it.ContinuationToken() == "" {
		t.Fatalf("first upload: %v", e)
	}
	it, err = s.List("", m, pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	if o, e := it.Next(); e != nil || o.Path != "a&+%" || o.MustGetMultipartID() != "second" || it.ContinuationToken() != "" {
		t.Fatalf("resumed upload: %v", e)
	}
	for _, bad := range []string{"key", "&id", "a&%xx", "a&b&c"} {
		if _, err = s.List("", m, pairs.WithContinuationToken(bad)); !errors.Is(err, types.ErrInvalidContinuationToken) {
			t.Errorf("invalid upload marker %q: %v", bad, err)
		}
	}
}

func TestResumeParts(t *testing.T) {
	_, s := listingServer(t, func(q url.Values) string {
		if q.Get("uploadId") != "upload" {
			t.Errorf("upload %v", q)
		}
		if q.Get("part-number-marker") == "0" {
			return `<ListPartsResult><IsTruncated>true</IsTruncated><NextPartNumberMarker>3</NextPartNumberMarker><Part><PartNumber>3</PartNumber></Part></ListPartsResult>`
		}
		if q.Get("part-number-marker") != "3" {
			t.Errorf("marker %v", q)
		}
		return `<ListPartsResult><Part><PartNumber>9</PartNumber></Part></ListPartsResult>`
	})
	o := s.Create("file", pairs.WithMultipartID("upload"))
	it, err := s.ListMultipart(o)
	if err != nil {
		t.Fatal(err)
	}
	if p, e := it.Next(); e != nil || p.Index != 2 || it.ContinuationToken() == "" {
		t.Fatalf("first part: %v", e)
	}
	token := pairs.WithContinuationToken(it.ContinuationToken())
	it, err = s.ListMultipart(o, token)
	if err != nil {
		t.Fatal(err)
	}
	if p, e := it.Next(); e != nil || p.Index != 8 || it.ContinuationToken() != "" {
		t.Fatalf("resumed part: %v", e)
	}
	req, err := s.QuerySignHTTPListMultipart(o, time.Minute, token)
	if err != nil || req.URL.Query().Get("part-number-marker") != "3" {
		t.Fatalf("signed parts: %v", err)
	}
	for _, bad := range []string{"0", "03", "-1", "10000", "x"} {
		if _, err = s.ListMultipart(o, pairs.WithContinuationToken(bad)); !errors.Is(err, types.ErrInvalidContinuationToken) {
			t.Errorf("invalid part marker %q: %v", bad, err)
		}
	}
}

func TestResumeBuckets(t *testing.T) {
	svc, _ := listingServer(t, func(q url.Values) string {
		if q.Get("marker") == "" {
			return `<ListAllMyBucketsResult><IsTruncated>true</IsTruncated><NextMarker>first</NextMarker><Buckets><Bucket><Name>first</Name></Bucket></Buckets></ListAllMyBucketsResult>`
		}
		if q.Get("marker") != "first" {
			t.Errorf("marker %v", q)
		}
		return `<ListAllMyBucketsResult><Buckets><Bucket><Name>second</Name></Bucket></Buckets></ListAllMyBucketsResult>`
	})
	it, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	if s, e := it.Next(); e != nil || s.Metadata().Name != "first" || it.ContinuationToken() == "" {
		t.Fatalf("first bucket: %v", e)
	}
	it, err = svc.List(pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	if s, e := it.Next(); e != nil || s.Metadata().Name != "second" || it.ContinuationToken() != "" {
		t.Fatalf("resumed bucket: %v", e)
	}
}

func TestStalledListing(t *testing.T) {
	_, s := listingServer(t, func(q url.Values) string {
		return `<ListBucketResult><IsTruncated>true</IsTruncated><NextMarker>same</NextMarker><Contents><Key>work/a</Key></Contents></ListBucketResult>`
	})
	it, err := s.List("", pairs.WithContinuationToken("same"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = it.Next(); !errors.Is(err, io.ErrNoProgress) {
		t.Fatal(err)
	}
}

func TestTruncatedDirectoryNeedsMarker(t *testing.T) {
	_, s := listingServer(t, func(q url.Values) string {
		return `<ListBucketResult><IsTruncated>true</IsTruncated><CommonPrefixes><Prefix>work/dir/</Prefix></CommonPrefixes><Contents><Key>work/a</Key></Contents></ListBucketResult>`
	})
	it, err := s.List("", pairs.WithListMode(types.ListModeDir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = it.Next(); !errors.Is(err, io.ErrNoProgress) {
		t.Fatal(err)
	}
}
