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
package tests

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/tests"
)

func TestStorage(t *testing.T) {
	if os.Getenv("STORAGE_S3_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_S3_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestStorager(t, setupTest(t))
}

func TestMultiparter(t *testing.T) {
	if os.Getenv("STORAGE_S3_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_S3_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestMultiparter(t, setupTest(t))
}

func TestDirer(t *testing.T) {
	if os.Getenv("STORAGE_S3_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_S3_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestDirer(t, setupTest(t))
}

func TestLinker(t *testing.T) {
	if os.Getenv("STORAGE_S3_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_S3_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestLinker(t, setupTest(t))
}

func TestHTTPSigner(t *testing.T) {
	if os.Getenv("STORAGE_S3_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_S3_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestStorageHTTPSignerWrite(t, setupTest(t))
	tests.TestStorageHTTPSignerRead(t, setupTest(t))
	t.Run("Delete", func(t *testing.T) { tests.TestStorageHTTPSignerDelete(t, setupTest(t)) })
	t.Run("Multipart", func(t *testing.T) { tests.TestMultipartHTTPSigner(t, setupTest(t)) })
}

// https://github.com/rgglez/go-storage/issues/741
func TestIssue741(t *testing.T) {
	if os.Getenv("STORAGE_S3_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_S3_INTEGRATION_TEST is not 'on', skipped")
	}
	store := setupTest(t)

	content := []byte("Hello, World!")
	r := bytes.NewReader(content)

	const key = "IMG@@@¥&_0960.jpg"
	if _, err := store.Write(key, r, int64(len(content))); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(key); err != nil {
		t.Error(err)
	}
}

func TestSignedUploadPart(t *testing.T) {
	if os.Getenv("STORAGE_S3_INTEGRATION_TEST") != "on" {
		t.Skip("S3 integration disabled")
	}
	store := setupTest(t)
	o, err := store.CreateMultipart("signed-part")
	if err != nil {
		t.Fatal(err)
	}
	id := o.MustGetMultipartID()
	t.Cleanup(func() {
		if err := store.Delete(o.Path, pairs.WithMultipartID(id)); err != nil {
			t.Error(err)
		}
	})
	req, err := store.QuerySignHTTPWriteMultipart(o, 4, 0, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	q := req.URL.Query()
	if req.Method != http.MethodPut || q.Get("uploadId") != id || q.Get("partNumber") != "1" ||
		q.Get("X-Amz-Expires") != "60" || q.Get("X-Amz-Signature") == "" || req.ContentLength != 4 {
		t.Fatal("invalid signed UploadPart request")
	}
	req.Body = io.NopCloser(bytes.NewBufferString("data"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal("signed upload failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("ETag") == "" {
		t.Fatalf("signed upload returned %s or missing ETag", resp.Status)
	}
	it, err := store.ListMultipart(o)
	if err != nil {
		t.Fatal(err)
	}
	if part, err := it.Next(); err != nil || part.Index != 0 || part.Size != 4 || part.ETag != resp.Header.Get("ETag") {
		t.Fatalf("missing or incorrect uploaded part: %v", err)
	}
}

func TestExpiredSignedDelete(t *testing.T) {
	if os.Getenv("STORAGE_S3_INTEGRATION_TEST") != "on" {
		t.Skip("requires S3 integration")
	}
	s := setupTest(t)
	const key = "expire +ñ.txt"
	if _, err := s.Write(key, bytes.NewBufferString("keep"), 4); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Delete(key); err != nil {
			t.Error(err)
		}
	})
	req, err := s.QuerySignHTTPDelete(key, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal("failed to send expired DELETE")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expired DELETE returned %s", resp.Status)
	}
	if _, err := s.Stat(key); err != nil {
		t.Fatal(err)
	}
	fresh, err := s.QuerySignHTTPDelete(key, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := client.Do(fresh)
	if err != nil {
		t.Fatal("failed to send fresh DELETE")
	}
	defer ok.Body.Close()
	if ok.StatusCode != http.StatusNoContent {
		t.Fatalf("fresh DELETE returned %s", ok.Status)
	}
}
