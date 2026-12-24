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
package us3

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func TestPagination(t *testing.T) {
	for _, resume := range []bool{false, true} {
		t.Run(fmt.Sprintf("resume=%t", resume), func(t *testing.T) { testPagination(t, resume) })
	}
}
func testPagination(t *testing.T, resume bool) {
	calls := 0
	_, st := fixture(t, func(r *http.Request) *http.Response {
		calls++
		auth := r.Header.Get("Authorization")
		if r.Method != "GET" || r.URL.Host != "s3-cn-bj.ufileos.com" || !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=public/") || !strings.Contains(auth, "/cn-bj/s3/aws4_request") {
			t.Fatalf("incorrect regional request: %v, %s", r.URL, auth)
		}
		q := r.URL.Query()
		switch calls {
		case 1, 2:
			if q.Get("prefix") != "data/folder/" || q.Get("delimiter") != "/" || q.Get("list-type") != "2" {
				t.Fatalf("list query: %v", q)
			}
			if calls == 1 {
				return response(200, `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>a+b</NextContinuationToken><CommonPrefixes><Prefix>data/folder/dir/</Prefix></CommonPrefixes></ListBucketResult>`)
			}
			if q.Get("continuation-token") != "a+b" {
				t.Fatal("lost object token")
			}
			return response(200, `<ListBucketResult><Contents><Key>data/folder/file</Key></Contents></ListBucketResult>`)
		case 3, 4:
			if !q.Has("uploads") || q.Get("prefix") != "data/folder" {
				t.Fatal(q)
			}
			if calls == 3 {
				return response(200, `<ListMultipartUploadsResult><IsTruncated>true</IsTruncated><NextKeyMarker>data/folder</NextKeyMarker><NextUploadIdMarker>id1</NextUploadIdMarker><Upload><Key>data/folder</Key><UploadId>id1</UploadId></Upload></ListMultipartUploadsResult>`)
			}
			if q.Get("key-marker") != "data/folder" || q.Get("upload-id-marker") != "id1" {
				t.Fatal(q)
			}
			return response(200, `<ListMultipartUploadsResult><Upload><Key>data/folder</Key><UploadId>id2</UploadId></Upload></ListMultipartUploadsResult>`)
		case 5, 6:
			if q.Get("uploadId") != "id2" || r.URL.Path != "/my-bucket/data/folder" {
				t.Fatal(r.URL)
			}
			if calls == 5 {
				return response(200, `<ListPartsResult><IsTruncated>true</IsTruncated><NextPartNumberMarker>1</NextPartNumberMarker><Part><PartNumber>1</PartNumber><Size>8388608</Size><ETag>A</ETag></Part></ListPartsResult>`)
			}
			if q.Get("part-number-marker") != "1" {
				t.Fatal(q)
			}
			return response(200, `<ListPartsResult><Part><PartNumber>2</PartNumber><Size>2</Size><ETag>B</ETag></Part></ListPartsResult>`)
		default:
			t.Fatal("unexpected request")
		}
		return nil
	})
	it, err := st.List("folder", pairs.WithListMode(types.ListModeDir))
	if err != nil {
		t.Fatal(err)
	}
	for i, path := range []string{"folder/dir/", "folder/file"} {
		o, err := it.Next()
		if err != nil || o.Path != path || o.Mode.IsDir() != (i == 0) {
			t.Fatalf("item: %v %v", o, err)
		}
		if (i == 0) != (it.ContinuationToken() != "") {
			t.Fatal("unexpected item checkpoint")
		}
		if resume && i == 0 {
			it, err = st.List("folder", pairs.WithListMode(types.ListModeDir), pairs.WithContinuationToken(it.ContinuationToken()))
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := it.Next(); err != types.IterateDone {
		t.Fatal(err)
	}
	it, err = st.List("folder", pairs.WithListMode(types.ListModePart))
	if err != nil {
		t.Fatal(err)
	}
	var upload *types.Object
	for _, id := range []string{"id1", "id2"} {
		upload, err = it.Next()
		if err != nil || upload.MustGetMultipartID() != id {
			t.Fatalf("upload: %v %v", upload, err)
		}
		if (id == "id1") != (it.ContinuationToken() != "") {
			t.Fatal("unexpected upload checkpoint")
		}
		if resume && id == "id1" {
			it, err = st.List("folder", pairs.WithListMode(types.ListModePart), pairs.WithContinuationToken(it.ContinuationToken()))
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := it.Next(); err != types.IterateDone {
		t.Fatal(err)
	}
	parts, err := st.ListMultipart(upload)
	if err != nil {
		t.Fatal(err)
	}
	for i, tag := range []string{"A", "B"} {
		p, err := parts.Next()
		if err != nil || p.Index != i || p.ETag != tag {
			t.Fatalf("part: %v %v", p, err)
		}
		if (i == 0) != (parts.ContinuationToken() != "") {
			t.Fatal("unexpected part checkpoint")
		}
		if resume && i == 0 {
			parts, err = st.ListMultipart(upload, pairs.WithContinuationToken(parts.ContinuationToken()))
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := parts.Next(); err != types.IterateDone {
		t.Fatal(err)
	}
}

func TestReadFailures(t *testing.T) {
	_, st := fixture(t, func(r *http.Request) *http.Response {
		switch r.Method {
		case "HEAD":
			return response(404, "")
		case "DELETE":
			if strings.HasSuffix(r.URL.Path, "/bucket-missing") {
				return response(404, `<Error><Code>NoSuchBucket</Code></Error>`)
			}
			return response(403, `<Error><Code>AccessDenied</Code></Error>`)
		}
		return response(200, "entire object")
	})
	if _, err := st.Stat("missing"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Errorf("missing key: %v", err)
	}
	if err := st.Delete("bucket-missing"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Errorf("missing bucket: %v", err)
	}
	if err := st.Delete("denied"); !errors.Is(err, services.ErrPermissionDenied) {
		t.Errorf("denied: %v", err)
	}
	if n, err := st.Read("x", io.Discard, pairs.WithOffset(1)); n != 0 || !errors.Is(err, services.ErrUnexpected) {
		t.Errorf("ignored range: %d %v", n, err)
	}
}

func TestInvalidInput(t *testing.T) {
	_, st := fixture(t, func(*http.Request) *http.Response { t.Fatal("unexpected request"); return nil })
	if _, err := st.Read("x", io.Discard, pairs.WithOffset(math.MaxInt64), pairs.WithSize(2)); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if n, err := st.Read("x", io.Discard, pairs.WithSize(0)); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := st.WriteWithContext(ctx, "x", nil, 0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := st.Write("x", strings.NewReader("too short"), 42); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if _, err := st.Write("x", strings.NewReader(""), maxWriteSize+1); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if err := st.Delete("x", pairs.WithMultipartID("")); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	o := st.Create("x", pairs.WithMultipartID("upload"))
	for _, p := range []*types.Part{{Index: -1}, {Index: maxParts}, {Size: partSize + 1}} {
		if _, _, err := st.WriteMultipart(o, strings.NewReader(""), p.Size, p.Index); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Fatal(err)
		}
	}
	parts := []*types.Part{{Index: 1, Size: 1, ETag: "B"}, {Index: 0, Size: 1, ETag: "A"}}
	if err := st.CompleteMultipart(o, parts); !errors.Is(err, services.ErrRestrictionDissatisfied) || parts[0].Index != 1 || !o.Mode.IsPart() {
		t.Fatalf("invalid commit: %v", err)
	}
}

func TestStalledListing(t *testing.T) {
	_, st := fixture(t, func(*http.Request) *http.Response {
		return response(200, `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>same</NextContinuationToken></ListBucketResult>`)
	})
	it, err := st.List("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := it.Next(); !errors.Is(err, io.ErrNoProgress) {
		t.Fatal(err)
	}
}
