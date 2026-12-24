// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package tests

import (
	"fmt"
	"net/http"
	"testing"
)

// MultipartListingHandler serves two uploads for one key and nonconsecutive
// parts for the second upload, using the S3 XML listing format.
func MultipartListingHandler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/xml")
		switch {
		case q.Has("location"):
			fmt.Fprint(w, `<LocationConstraint>us-east-1</LocationConstraint>`)
		case q.Has("uploads"):
			if q.Get("prefix") != "work/file" {
				t.Errorf("prefix: %v", q)
			}
			if q.Get("key-marker") == "" {
				fmt.Fprint(w, `<ListMultipartUploadsResult><IsTruncated>true</IsTruncated><NextKeyMarker>work/file</NextKeyMarker><NextUploadIdMarker>a+/=</NextUploadIdMarker><Upload><Key>work/file</Key><UploadId>a+/=</UploadId></Upload></ListMultipartUploadsResult>`)
				return
			}
			if q.Get("key-marker") != "work/file" || q.Get("upload-id-marker") != "a+/=" {
				t.Errorf("upload markers: %v", q)
			}
			fmt.Fprint(w, `<ListMultipartUploadsResult><Upload><Key>work/file</Key><UploadId>b</UploadId></Upload></ListMultipartUploadsResult>`)
		case q.Get("uploadId") == "b":
			switch q.Get("part-number-marker") {
			case "", "0":
				fmt.Fprint(w, `<ListPartsResult><IsTruncated>true</IsTruncated><NextPartNumberMarker>3</NextPartNumberMarker><Part><PartNumber>3</PartNumber><ETag>first</ETag></Part></ListPartsResult>`)
			case "3":
				fmt.Fprint(w, `<ListPartsResult><Part><PartNumber>9</PartNumber><ETag>last</ETag></Part></ListPartsResult>`)
			default:
				t.Errorf("part marker: %v", q)
			}
		default:
			t.Errorf("unexpected listing: %v", q)
		}
	}
}
