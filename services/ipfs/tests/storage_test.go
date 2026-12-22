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
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func TestStorager(t *testing.T) {
	if os.Getenv("STORAGE_IPFS_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_IPFS_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestStorager(t, setupTest(t))
}

func TestCopier(t *testing.T) {
	if os.Getenv("STORAGE_IPFS_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_IPFS_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestCopier(t, setupTest(t))
}

func TestMover(t *testing.T) {
	if os.Getenv("STORAGE_IPFS_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_IPFS_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestMover(t, setupTest(t))
}

func TestStorageHttpSignerRead(t *testing.T) {
	if os.Getenv("STORAGE_IPFS_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_IPFS_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestStorageHTTPSignerRead(t, setupTest(t))
}

func TestGatewayURL(t *testing.T) {
	if os.Getenv("STORAGE_IPFS_INTEGRATION_TEST") != "on" {
		t.Skip("requires IPFS and its HTTP gateway")
	}
	s := setupTest(t)
	const key, data = "gateway", "public CID"
	if _, err := s.Write(key, strings.NewReader(data), int64(len(data))); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Delete(key); err != nil {
			t.Error(err)
		}
	})
	if _, err := s.QuerySignHTTPDelete(key, time.Minute); !errors.Is(err, types.ErrNotImplemented) {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.QuerySignHTTPWrite(key, 1, time.Minute); !errors.Is(err, types.ErrNotImplemented) {
		t.Fatalf("write: %v", err)
	}
	short, err := s.QuerySignHTTPRead(key, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	long, err := s.QuerySignHTTPRead(key, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if short.Method != http.MethodGet || !strings.HasPrefix(short.URL.Path, "/ipfs/") || short.URL.RawQuery != "" || short.URL.String() != long.URL.String() {
		t.Fatal("expected the same public CID URL for both lifetimes")
	}
	time.Sleep(2 * time.Second)
	client := http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(short)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK || string(body) != data {
		t.Fatalf("GET after requested expiration: %d, %v", resp.StatusCode, err)
	}
}
