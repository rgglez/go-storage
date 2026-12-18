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
package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
)

func TestConnectionStrings(t *testing.T) {
	for _, tt := range []struct {
		label, body string
		want        Factory
	}{
		{"empty", "", Factory{}},
		{"root", "/?", Factory{WorkDir: "/"}},
		{"name", "bucket", Factory{Name: "bucket"}},
		{"prefix", "bucket/a//b/", Factory{Name: "bucket", WorkDir: "/a//b/"}},
		{"no name", "/data/?credential=env", Factory{WorkDir: "/data/", Credential: "env"}},
		{"dotted name", "archive.example.com/data", Factory{Name: "archive.example.com", WorkDir: "/data"}},
		{"explicit endpoint", "bucket?endpoint=https://example.com:9000&credential=a+b%26c=d/e?f", Factory{Name: "bucket", Endpoint: "https://example.com:9000", Credential: "a+b&c=d/e?f"}},
		{"query only", "?endpoint=https://example.com&name=test&work_dir=/data/", Factory{Name: "test", Endpoint: "https://example.com", WorkDir: "/data/"}},
		{"legacy protocol", "http:localhost:9000/bucket/path", Factory{Endpoint: "http:localhost:9000", Name: "bucket", WorkDir: "/path"}},
		{"legacy host port", "localhost:9000/bucket", Factory{Endpoint: "localhost:9000", Name: "bucket"}},
		{"legacy credential", "hmac:test:fake@example.org/bucket/", Factory{Credential: "hmac:test:fake", Endpoint: "example.org", Name: "bucket", WorkDir: "/"}},
		{"legacy URL", "hmac:test:fake@https://example.org/bucket/data", Factory{Credential: "hmac:test:fake", Endpoint: "https://example.org", Name: "bucket", WorkDir: "/data"}},
		{"override", "bucket/data?name=first&name=last&work_dir=/dir/&disable_uri_cleaning&disable_uri_cleaning=false&&default_storage_class=cold", Factory{Name: "last", WorkDir: "/dir/", DefaultStorageClass: "cold"}},
	} {
		t.Run(tt.label, func(t *testing.T) {
			got, err := services.NewFactoryFromString(Type + "://" + tt.body)
			if err != nil {
				t.Fatal(err)
			}
			if *got.(*Factory) != tt.want {
				t.Error("incorrect connection fields")
			}
		})
	}
}

func TestInvalidConnectionStrings(t *testing.T) {
	for _, body := range []string{"@host/bucket", "user@/bucket", "user@@host/bucket", "https:///bucket", "http:/bucket", "bucket?disable_uri_cleaning=private", "bucket?credential=private&unknown=true", "bucket?location", "?credential=private%XX", "bucket?=private"} {
		initial := Factory{Name: "original"}
		f := initial
		err := f.FromString(body)
		if !errors.Is(err, services.ErrConnectionStringInvalid) || strings.Contains(err.Error(), "private") || f != initial {
			t.Errorf("expected a redacted error and unchanged factory for %q", body)
		}
	}
	got, err := services.NewFactoryFromString(Type+"://bucket?disable_uri_cleaning=private", pairs.WithCredential("private"))
	var initErr services.InitError
	if got != nil || !errors.As(err, &initErr) || initErr.Op != "parse_conn" || !errors.Is(err, services.ErrConnectionStringInvalid) || strings.Contains(err.Error(), "private") {
		t.Fatal("expected a redacted parse_conn error")
	}
}
