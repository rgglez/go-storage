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
package oss_test

import (
	"testing"
	"time"

	oss "github.com/rgglez/go-storage/services/oss/v3"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

// SignURL is computed locally, so no credentials or network are needed.
func newTestStorager(t *testing.T) types.Storager {
	t.Helper()

	store, err := oss.NewStorager(
		pairs.WithCredential("hmac:test-ak:test-sk"),
		pairs.WithName("test-bucket"),
		pairs.WithEndpoint("https:oss-cn-hangzhou.aliyuncs.com"),
		pairs.WithWorkDir("/"),
	)
	if err != nil {
		t.Fatalf("new storager: %v", err)
	}
	return store
}

func TestQuerySignHTTPWriteContentType(t *testing.T) {
	store := newTestStorager(t)

	var withCT, withoutCT = func() (a, b string) {
		// The date is second-granular: retry so a tick between the two calls
		// cannot be mistaken for a signature difference.
		for i := 0; i < 3; i++ {
			reqA, err := store.QuerySignHTTPWrite("hello.txt", 42, time.Hour, pairs.WithContentType("image/png"))
			if err != nil {
				t.Fatalf("sign with content type: %v", err)
			}
			reqB, err := store.QuerySignHTTPWrite("hello.txt", 42, time.Hour)
			if err != nil {
				t.Fatalf("sign without content type: %v", err)
			}

			if got := reqA.Header.Get("Content-Type"); got != "image/png" {
				t.Fatalf("signed request must carry the header the client has to replay, got %q", got)
			}
			if got := reqB.Header.Get("Content-Type"); got != "" {
				t.Fatalf("unsigned content type must not be set as a header, got %q", got)
			}

			qa, qb := reqA.URL.Query(), reqB.URL.Query()
			if qa.Get("x-oss-date") == qb.Get("x-oss-date") {
				return qa.Get("x-oss-signature"), qb.Get("x-oss-signature")
			}
		}
		t.Fatal("The date kept drifting between calls")
		return "", ""
	}()

	// Proves the content type reached the string to sign, not just the header.
	if withCT == withoutCT {
		t.Fatalf("content type did not change the signature: %q", withCT)
	}
	if withCT == "" {
		t.Fatal("empty signature")
	}
}

func TestQuerySignHTTPWriteDefaults(t *testing.T) {
	store, err := oss.NewStorager(pairs.WithCredential("hmac:test-ak:test-sk"), pairs.WithName("test-bucket"),
		pairs.WithEndpoint("https:oss-cn-hangzhou.aliyuncs.com"),
		pairs.WithDefaultContentType("image/png"), oss.WithDefaultStorageClass("Standard"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		opts []types.Pair
		want string
	}{
		{nil, "image/png"}, {[]types.Pair{pairs.WithContentType("text/plain")}, "text/plain"},
	} {
		req, err := store.QuerySignHTTPWrite("file", 5, time.Minute, tt.opts...)
		if err != nil {
			t.Fatal(err)
		}
		if got := req.Header.Get("Content-Type"); got != tt.want {
			t.Errorf("signed Content-Type %q, want %q", got, tt.want)
		}
	}
}
