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
	"os"
	"testing"

	"github.com/google/uuid"

	dropbox "github.com/rgglez/go-storage/services/dropbox/v3"
	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func setupTest(t *testing.T) types.Storager {
	t.Helper()
	dir := "/" + uuid.NewString()
	t.Logf("Dropbox test directory: %s", dir)

	store, err := dropbox.NewStorager(
		ps.WithCredential(os.Getenv("STORAGE_DROPBOX_CREDENTIAL")),
		// The shared absolute path test appends a name to Metadata().WorkDir.
		ps.WithWorkDir(dir+"/"),
	)
	if err != nil {
		t.Fatalf("new storager: %v", err)
	}

	t.Cleanup(func() {
		if err := store.Delete(dir); err != nil {
			t.Errorf("cleanup: %v", err)
			return
		}
		if _, err := store.Stat(dir); !errors.Is(err, services.ErrObjectNotExist) {
			t.Errorf("expected test directory to be absent after cleanup: %v", err)
		}
	})
	return store
}
