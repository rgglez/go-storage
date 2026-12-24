// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package oss_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rgglez/go-storage/services/oss/v3"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func signatureStore(t *testing.T, opts ...types.Pair) types.Storager {
	t.Helper()
	s, err := oss.NewStorager(append(opts, pairs.WithCredential("hmac:test:fake"), pairs.WithName("test-bucket"))...)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// OSS rejects signature V1 on new buckets. V4 needs the region.
func TestSignatureRegion(t *testing.T) {
	for _, tt := range []struct{ endpoint, location, region string }{
		{"https:oss-us-west-1.aliyuncs.com", "", "us-west-1"},
		{"https:oss-cn-hangzhou-internal.aliyuncs.com", "", "cn-hangzhou"},
		{"http:oss-ap-southeast-1.aliyuncs.com:80", "", "ap-southeast-1"},
		{"https:files.example.com", "eu-central-1", "eu-central-1"},
		{"https:oss-us-west-1.aliyuncs.com", "us-east-1", "us-east-1"},
		// The region is unknown or differs from the host name, so V1 is kept.
		{"https:files.example.com", "", ""},
		{"https:oss-accelerate.aliyuncs.com", "", ""},
		{"https:oss-accelerate-overseas.aliyuncs.com", "", ""},
		{"https:oss-cn-hzfinance.aliyuncs.com", "", ""},
		{"https:oss-cn-hzjbp-a-internal.aliyuncs.com", "", ""},
		{"https:oss-us-west-1.aliyuncs.com.example.com", "", ""},
	} {
		t.Run(tt.endpoint+"/"+tt.location, func(t *testing.T) {
			s := signatureStore(t, pairs.WithEndpoint(tt.endpoint), pairs.WithLocation(tt.location))
			for name, sign := range map[string]func() (*http.Request, error){
				"read":   func() (*http.Request, error) { return s.QuerySignHTTPRead("a", time.Hour) },
				"write":  func() (*http.Request, error) { return s.QuerySignHTTPWrite("a", 1, time.Hour) },
				"delete": func() (*http.Request, error) { return s.QuerySignHTTPDelete("a", time.Hour) },
			} {
				req, err := sign()
				if err != nil {
					t.Fatal(name, err)
				}
				q := req.URL.Query()
				if tt.region == "" {
					if q.Get("Signature") == "" || q.Has("x-oss-signature") {
						t.Fatalf("%s: expected V1, got %v", name, q)
					}
					continue
				}
				scope := "/" + tt.region + "/oss/aliyun_v4_request"
				if q.Get("x-oss-signature-version") != "OSS4-HMAC-SHA256" || !strings.HasSuffix(q.Get("x-oss-credential"), scope) ||
					len(q.Get("x-oss-signature")) != 64 || q.Has("Signature") {
					t.Fatalf("%s: expected V4 for %s, got %v", name, tt.region, q)
				}
			}
		})
	}
}

func TestSignatureHeader(t *testing.T) {
	var auth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
	}))
	defer server.Close()
	for location, want := range map[string]string{"us-west-1": "OSS4-HMAC-SHA256 Credential=test/", "": "OSS test:"} {
		s := signatureStore(t, pairs.WithEndpoint(server.URL), pairs.WithLocation(location))
		if _, err := s.Write("a", strings.NewReader("x"), 1); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(auth, want) || !strings.Contains(auth, location) {
			t.Fatalf("location %q signed as %q", location, auth)
		}
	}
}

// V4 URLs are valid for seven days at most.
func TestSignatureExpiry(t *testing.T) {
	const week = 7 * 24 * time.Hour
	v4 := signatureStore(t, pairs.WithEndpoint("https:oss-us-west-1.aliyuncs.com"))
	if _, err := v4.QuerySignHTTPRead("a", week); err != nil {
		t.Fatal(err)
	}
	if _, err := v4.QuerySignHTTPRead("a", week+time.Second); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	v1 := signatureStore(t, pairs.WithEndpoint("https:files.example.com"))
	if _, err := v1.QuerySignHTTPRead("a", week+time.Second); err != nil {
		t.Fatal(err)
	}
}
