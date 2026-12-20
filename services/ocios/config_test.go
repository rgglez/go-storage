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
package ocios

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func testConfig(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "test.pem")
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "config")
	data := "[DEFAULT]\nuser=ocid1.user.oc1..test\ntenancy=ocid1.tenancy.oc1..test\nfingerprint=aa:bb:cc\nregion=us-phoenix-1\nkey_file=" + file + "\n"
	if err := os.WriteFile(cfg, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return "file:" + cfg
}

func TestDocumentedConfig(t *testing.T) {
	cred := testConfig(t)
	st, err := services.NewStoragerFromString("ocios://test-bucket/data/?credential=" + cred + "&location=us-ashburn-1")
	if err != nil {
		t.Fatal(err)
	}
	m := st.Metadata()
	if m.Name != "test-bucket" || m.WorkDir != "/data/" || m.MustGetLocation() != "us-ashburn-1" || !st.Features().CompleteMultipart || strings.Contains(st.String(), cred) {
		t.Fatal(st, m)
	}
}

func TestInvalidConfig(t *testing.T) {
	valid := pairs.WithCredential(testConfig(t))
	name := pairs.WithName("bucket")
	region := pairs.WithLocation("us-phoenix-1")
	for _, opts := range [][]types.Pair{
		nil,
		{valid, name},
		{valid, region},
		{valid, name, pairs.WithLocation("bad/path")},
		{valid, name, region, WithNamespace("../other")},
		{pairs.WithCredential("hmac:user:secret"), name, region},
		{pairs.WithCredential("file:" + filepath.Join(t.TempDir(), "missing")), name, region},
	} {
		st, err := NewStorager(opts...)
		var init services.InitError
		if st != nil || !errors.As(err, &init) || init.Op != "new_storager" || errors.Is(err, types.ErrNotImplemented) || strings.Contains(err.Error(), "secret") {
			t.Errorf("unexpected result %v, %v", st, err)
		}
	}
}

func TestServiceProfile(t *testing.T) {
	cred := testConfig(t)
	opts := []types.Pair{pairs.WithCredential(cred), pairs.WithLocation("us-ashburn-1"), WithNamespace("test-ns")}
	srv, err := NewServicer(opts...)
	if err != nil {
		t.Fatal(err)
	}
	if srv.(*Service).client.namespace != "test-ns" {
		t.Fatal("namespace override ignored")
	}
	keyFile := filepath.Join(filepath.Dir(strings.TrimPrefix(cred, "file:")), "test.pem")
	if err := os.WriteFile(keyFile, []byte("invalid private key"), 0600); err != nil {
		t.Fatal(err)
	}
	srv, err = NewServicer(opts...)
	var init services.InitError
	if srv != nil || !errors.As(err, &init) || init.Op != "new_servicer" {
		t.Fatal(srv, err)
	}
}
