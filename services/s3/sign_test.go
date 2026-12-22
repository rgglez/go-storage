// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package s3

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func signingStore(t *testing.T) types.Storager {
	t.Helper()
	isolateAWSConfig(t)
	store, err := NewStorager(pairs.WithCredential("hmac:test:fake"), pairs.WithName("test-bucket"),
		pairs.WithLocation("us-east-1"), pairs.WithWorkDir("/work/"), pairs.WithEnableVirtualDir(),
		pairs.WithEndpoint("http:127.0.0.1:1"), WithForcePathStyle(), pairs.WithDefaultContentType("text/plain"))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestSignedOperations(t *testing.T) {
	store := signingStore(t)
	const key = "a//ñ +?#%.txt"
	const id = "id+/=?&"
	o := store.Create(key, pairs.WithMultipartID(id))
	const ttl = 73 * time.Second
	owner := WithExpectedBucketOwner("123456789012")
	check := func(t *testing.T, r *http.Request, err error, method, path, upload string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		q := r.URL.Query()
		if r.Method != method || r.URL.Host != "127.0.0.1:1" || r.URL.Path != "/test-bucket/work/"+path || q.Get("uploadId") != upload || q.Get("X-Amz-Expires") != "73" || q.Get("X-Amz-Signature") == "" || q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" {
			t.Fatal("incorrect method, key, upload ID or expiration")
		}
		if r.Header.Get("Authorization") != "" || r.Header.Get("X-Amz-Expected-Bucket-Owner") != "123456789012" || !strings.Contains(q.Get("X-Amz-SignedHeaders"), "x-amz-expected-bucket-owner") {
			t.Fatal("missing signed owner header")
		}
	}
	t.Run("delete", func(t *testing.T) {
		r, e := store.QuerySignHTTPDelete(key, ttl, owner, pairs.WithObjectMode(types.ModeDir))
		check(t, r, e, "DELETE", key+"/", "")
	})
	t.Run("abort", func(t *testing.T) {
		r, e := store.QuerySignHTTPDelete(key, ttl, owner, pairs.WithMultipartID(id))
		check(t, r, e, "DELETE", key, id)
	})
	t.Run("create", func(t *testing.T) {
		r, e := store.QuerySignHTTPCreateMultipart(key, ttl, owner, WithStorageClass("STANDARD"))
		check(t, r, e, "POST", key, "")
		if !r.URL.Query().Has("uploads") || r.Header.Get("Content-Type") != "text/plain" || r.Header.Get("X-Amz-Storage-Class") != "STANDARD" {
			t.Fatal("missing creation options")
		}
	})
	t.Run("upload", func(t *testing.T) {
		r, err := store.QuerySignHTTPWriteMultipart(o, 4, 0, ttl, owner)
		check(t, r, err, "PUT", key, id)
		if r.URL.Query().Get("partNumber") != "1" || r.ContentLength != 4 {
			t.Fatal("incorrect upload parameters")
		}
	})
	t.Run("list", func(t *testing.T) {
		r, e := store.QuerySignHTTPListMultipart(o, ttl, owner, pairs.WithContinuationToken("9"))
		check(t, r, e, "GET", key, id)
		if r.URL.Query().Get("part-number-marker") != "9" {
			t.Fatal("missing marker")
		}
	})
	t.Run("complete", func(t *testing.T) {
		parts := []*types.Part{{Index: 2, ETag: "last"}, {Index: 0, ETag: "a&b"}}
		r, e := store.QuerySignHTTPCompleteMultipart(o, parts, ttl, owner)
		check(t, r, e, "POST", key, id)
		if r.Body == nil || r.GetBody == nil || !o.Mode.IsPart() || parts[0].Index != 2 {
			t.Fatal("missing XML body or mutated input")
		}
		defer r.Body.Close()
		data, err := io.ReadAll(r.Body)
		var doc struct {
			Parts []struct {
				PartNumber int
				ETag       string
			} `xml:"Part"`
		}
		if err != nil || int64(len(data)) != r.ContentLength || xml.Unmarshal(data, &doc) != nil || len(doc.Parts) != 2 || doc.Parts[0].PartNumber != 1 || doc.Parts[0].ETag != "a&b" || doc.Parts[1].PartNumber != 3 {
			t.Fatal("invalid completion XML")
		}
	})
}

func TestInvalidSignedOperations(t *testing.T) {
	s := signingStore(t)
	for _, ttl := range []time.Duration{-time.Second, time.Millisecond, 7*24*time.Hour + time.Second} {
		if _, err := s.QuerySignHTTPDelete("key", ttl); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Errorf("expiry %v: %v", ttl, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.QuerySignHTTPCreateMultipartWithContext(ctx, "key", time.Minute); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if _, err := s.QuerySignHTTPDelete("key", time.Minute, pairs.WithMultipartID("")); err == nil {
		t.Error("accepted empty abort ID")
	}
	for _, o := range []*types.Object{nil, s.Create("file"), s.Create("file", pairs.WithMultipartID(""))} {
		if _, err := s.QuerySignHTTPWriteMultipart(o, 4, 0, time.Minute); err == nil {
			t.Error("accepted invalid upload")
		}
		if _, err := s.QuerySignHTTPListMultipart(o, time.Minute); err == nil {
			t.Error("accepted invalid upload")
		}
		if _, err := s.QuerySignHTTPCompleteMultipart(o, []*types.Part{{ETag: "a"}}, time.Minute); err == nil {
			t.Error("accepted invalid upload")
		}
	}
	o := s.Create("key", pairs.WithMultipartID("upload"))
	for _, parts := range [][]*types.Part{nil, {nil}, {{Index: -1, ETag: "a"}}, {{Index: 10000, ETag: "a"}}, {{Index: 0}}, {{ETag: "a"}, {ETag: "b"}}} {
		if _, err := s.QuerySignHTTPCompleteMultipart(o, parts, time.Minute); err == nil {
			t.Error("accepted invalid parts")
		}
	}
	if _, err := s.QuerySignHTTPListMultipart(o, time.Minute, pairs.WithContinuationToken("00")); !errors.Is(err, types.ErrInvalidContinuationToken) {
		t.Error(err)
	}
}
