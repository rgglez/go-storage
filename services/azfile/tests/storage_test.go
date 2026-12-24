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
	"crypto/md5"
	"encoding/base64"
	"math/rand"
	"os"
	"strconv"
	"testing"

	"github.com/rgglez/go-storage/services/azfile"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func TestStorage(t *testing.T) {
	if os.Getenv("STORAGE_AZFILE_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_AZFILE_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestStorager(t, setupTest(t))
}

func TestDir(t *testing.T) {
	if os.Getenv("STORAGE_AZFILE_INTEGRATION_TEST") != "on" {
		t.Skipf("STORAGE_AZFILE_INTEGRATION_TEST is not 'on', skipped")
	}
	tests.TestDirer(t, setupTest(t))
}

// Share and bucket administration requires separate opt-in from object tests.
func TestServicer(t *testing.T) {
	if os.Getenv("STORAGE_AZFILE_SERVICE_TEST") != "on" {
		t.Skip("STORAGE_AZFILE_SERVICE_TEST is not on")
	}
	srv, err := azfile.NewServicer(pairs.WithCredential(os.Getenv("STORAGE_AZFILE_CREDENTIAL")), pairs.WithEndpoint(os.Getenv("STORAGE_AZFILE_ENDPOINT")))
	if err != nil {
		t.Fatal(err)
	}
	tests.TestServicer(t, srv)
}

func TestAppender(t *testing.T) {
	if os.Getenv("STORAGE_AZFILE_INTEGRATION_TEST") != "on" {
		t.Skip("STORAGE_AZFILE_INTEGRATION_TEST is not on")
	}
	tests.TestAppender(t, setupTest(t))
}

// Azure accepts up to 4 MiB per range, so larger files need several requests.
func TestWriteRanges(t *testing.T) {
	if os.Getenv("STORAGE_AZFILE_INTEGRATION_TEST") != "on" {
		t.Skip("STORAGE_AZFILE_INTEGRATION_TEST is not on")
	}
	store := setupTest(t)
	const limit = 4 << 20
	content := make([]byte, 2*limit+1)
	rand.New(rand.NewSource(1)).Read(content)
	t.Cleanup(func() {
		if err := store.Delete("ranges.bin"); err != nil {
			t.Error(err)
		}
	})
	for _, size := range []int{limit, limit + 1, 2*limit + 1} {
		sum := md5.Sum(content[:size])
		for name, opts := range map[string][]types.Pair{
			"plain": nil,
			"md5":   {pairs.WithContentMd5(base64.StdEncoding.EncodeToString(sum[:]))},
		} {
			t.Run(strconv.Itoa(size)+"/"+name, func(t *testing.T) {
				n, err := store.Write("ranges.bin", bytes.NewReader(content), int64(size), opts...)
				if err != nil || n != int64(size) {
					t.Fatalf("wrote %d of %d bytes: %v", n, size, err)
				}
				var buf bytes.Buffer
				if _, err := store.Read("ranges.bin", &buf); err != nil || !bytes.Equal(buf.Bytes(), content[:size]) {
					t.Fatalf("content differs, read %d of %d bytes: %v", buf.Len(), size, err)
				}
			})
		}
	}
}
