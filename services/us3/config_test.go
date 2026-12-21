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
package us3

import (
	"errors"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func TestDocumentedConfig(t *testing.T) {
	const conn = "us3://my-bucket/data/?credential=hmac:PUBLIC_KEY:PRIVATE_KEY&endpoint=https://cn-bj.ufileos.com"
	st, err := services.NewStoragerFromString(conn)
	if err != nil {
		t.Fatal(err)
	}
	m := st.Metadata()
	if m.Service != Type || m.Name != "my-bucket" || m.WorkDir != "/data/" {
		t.Fatalf("unexpected metadata: %+v", m)
	}
	if _, err := services.NewServicerFromString(conn); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidConfig(t *testing.T) {
	good := []types.Pair{pairs.WithName("my-bucket"), pairs.WithCredential("hmac:public:secret"), pairs.WithEndpoint("https://s3-cn-bj.ufileos.com")}
	for _, bad := range []types.Pair{
		pairs.WithCredential("hmac"), pairs.WithCredential("hmac::secret"), pairs.WithCredential("basic:public:secret"), pairs.WithCredential("hmac:public:secret:extra"),
		pairs.WithName(""), pairs.WithName("a/b"), pairs.WithName("-bad"), pairs.WithName(strings.Repeat("x", 64)),
		pairs.WithEndpoint("https://user:secret@cn-bj.ufileos.com"), pairs.WithEndpoint("https://cn-bj.ufileos.com/path"), pairs.WithEndpoint("http://cn-bj.ufileos.com"),
		pairs.WithLocation("cn-sh2"), pairs.WithEndpoint("http://127.0.0.1:9000"),
	} {
		opts := append(good, bad)
		v, err := NewStorager(opts...)
		if v != nil || !errors.Is(err, services.ErrRestrictionDissatisfied) || strings.Contains(err.Error(), "secret") {
			t.Errorf("bad %s: %v, %v", bad.Key, v, err)
		}
	}
	if v, err := NewServicer(); err == nil || v != nil {
		t.Fatal("accepted empty service configuration")
	}
}

func TestFactoryMap(t *testing.T) {
	st, err := services.NewStoragerFromMap(Type, map[string]interface{}{
		"name": "my-bucket", "endpoint": "https://s3-cn-bj.ufileos.com", "credential": "hmac:user:secret", "work_dir": "/data/", "enable_virtual_dir": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	m := st.Metadata()
	if v, ok := m.GetLocation(); !ok || v != "cn-bj" {
		t.Fatalf("location: %q", v)
	}
	if o := st.Create("dir", pairs.WithObjectMode(types.ModeDir)); o == nil || o.ID != "data/dir/" || !o.Mode.IsDir() {
		t.Fatalf("dir: %v", o)
	}
	s := st.(*Storage)
	for _, key := range []string{"data/x", "data//x", "other", "/leading"} {
		if s.key(s.relative(key)) != key {
			t.Errorf("lost key %q", key)
		}
	}
}
