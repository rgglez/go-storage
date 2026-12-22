// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package oss_test

import (
	"encoding/xml"
	"testing"
	"time"

	"github.com/rgglez/go-storage/services/oss/v3"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/tests"
)

func TestSignedRequests(t *testing.T) {
	s, err := oss.NewStorager(pairs.WithCredential("hmac:test:fake"), pairs.WithName("test-bucket"), pairs.WithWorkDir("/work/"), pairs.WithEndpoint("http:oss.test"))
	if err != nil {
		t.Fatal(err)
	}
	body := tests.TestSignedRequests(t, s, tests.SignedQuery{Signature: "Signature", Expires: "Expires", UploadID: "uploadId", PartNumber: "partNumber", FirstPart: 1})
	r, err := s.QuerySignHTTPCreateMultipart("object", time.Minute, pairs.WithContentType("text/plain"), oss.WithStorageClass("Standard"))
	if err != nil || r.Header.Get("Content-Type") != "text/plain" || r.Header.Get("X-Oss-Storage-Class") != "Standard" {
		t.Fatalf("missing creation headers: %v", err)
	}
	var result struct {
		XMLName xml.Name `xml:"CompleteMultipartUpload"`
		Part    struct {
			PartNumber int
			ETag       string
		}
	}
	if err := xml.Unmarshal(body, &result); err != nil || result.Part.PartNumber != 1 || result.Part.ETag != "tag" {
		t.Fatalf("bad completion XML %q: %v", body, err)
	}
}
