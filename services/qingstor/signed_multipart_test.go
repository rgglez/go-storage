// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package qingstor_test

import (
	"encoding/json"
	"testing"

	"github.com/rgglez/go-storage/services/qingstor/v4"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/tests"
)

func TestSignedRequests(t *testing.T) {
	s, err := qingstor.NewStorager(pairs.WithCredential("hmac:test:fake"), pairs.WithName("test-bucket"), pairs.WithWorkDir("/work/"), pairs.WithEndpoint("http:qingstor.test"), pairs.WithLocation("pek3a"))
	if err != nil {
		t.Fatal(err)
	}
	body := tests.TestSignedRequests(t, s, tests.SignedQuery{Signature: "signature", Expires: "expires", UploadID: "upload_id", PartNumber: "part_number"})
	var result struct {
		Parts []struct {
			Index *int   `json:"part_number"`
			ETag  string `json:"etag"`
			Size  int64  `json:"size"`
		} `json:"object_parts"`
	}
	if err := json.Unmarshal(body, &result); err != nil || len(result.Parts) != 1 || result.Parts[0].Index == nil || *result.Parts[0].Index != 0 || result.Parts[0].ETag != "tag" || result.Parts[0].Size != 4 {
		t.Fatalf("bad completion JSON %q: %v", body, err)
	}
}
