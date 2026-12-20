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
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/rgglez/go-storage/services/ocios"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func options() []types.Pair {
	return []types.Pair{
		pairs.WithCredential(os.Getenv("STORAGE_OCIOS_CREDENTIAL")),
		pairs.WithLocation(os.Getenv("STORAGE_OCIOS_LOCATION")),
		ocios.WithNamespace(os.Getenv("STORAGE_OCIOS_NAMESPACE")),
	}
}

func TestServicer(t *testing.T) {
	if os.Getenv("STORAGE_OCIOS_SERVICE_TEST") != "on" {
		t.Skip("STORAGE_OCIOS_SERVICE_TEST is not on")
	}
	opts := append(options(), ocios.WithCompartment(os.Getenv("STORAGE_OCIOS_COMPARTMENT")))
	srv, err := ocios.NewServicer(opts...)
	if err != nil {
		t.Fatal(err)
	}
	tests.TestServicer(t, srv)
}

func setup(t *testing.T) types.Storager {
	t.Helper()
	if os.Getenv("STORAGE_OCIOS_INTEGRATION_TEST") != "on" {
		t.Skip("STORAGE_OCIOS_INTEGRATION_TEST is not on")
	}
	opts := append(options(), pairs.WithName(os.Getenv("STORAGE_OCIOS_NAME")), pairs.WithWorkDir("/audit-"+uuid.NewString()+"/"))
	st, err := ocios.NewStorager(opts...)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestStorager(t *testing.T)           { tests.TestStorager(t, setup(t)) }
func TestMultiparter(t *testing.T)        { tests.TestMultiparter(t, setup(t)) }
func TestMultipartRoundTrip(t *testing.T) { tests.TestMultipartRoundTrip(t, setup(t)) }
