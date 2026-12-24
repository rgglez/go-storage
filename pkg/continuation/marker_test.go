// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package continuation

import (
	"errors"
	"io"
	"math"
	"strconv"
	"testing"

	"github.com/rgglez/go-storage/v5/types"
)

func TestOffset(t *testing.T) {
	for _, token := range []string{"-1", "+1", "0", "01", "1.5", strconv.Itoa(math.MaxInt)} {
		if _, err := Offset(token, 20); !errors.Is(err, types.ErrInvalidContinuationToken) {
			t.Errorf("offset %q: %v", token, err)
		}
	}
	for token, want := range map[string]int{"": 0, "20": 20} {
		if got, err := Offset(token, 20); err != nil || got != want {
			t.Errorf("offset %q: %d, %v", token, got, err)
		}
	}
}

func TestAdvanceUpload(t *testing.T) {
	key, id := "a&b", "id+1"
	for _, next := range []string{"", key} {
		if err := AdvanceUpload(&key, &id, next, id); !errors.Is(err, io.ErrNoProgress) || key != "a&b" || id != "id+1" {
			t.Fatalf("stalled page: %s, %s, %v", key, id, err)
		}
	}
	if err := AdvanceUpload(&key, &id, key, "id+2"); err != nil {
		t.Fatal(err)
	}
	k, u, err := UploadMarkers(UploadToken(key, id))
	if err != nil || k != "a&b" || u != "id+2" {
		t.Fatal(k, u, err)
	}
}
