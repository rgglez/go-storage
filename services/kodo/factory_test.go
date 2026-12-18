package kodo

import (
	"errors"
	"testing"

	"github.com/rgglez/go-storage/v5/services"
)

func TestFactoryMapInt(t *testing.T) {
	f := Factory{}
	if err := f.FromMap(map[string]interface{}{"default_storage_class": 1}); err != nil || f.DefaultStorageClass != 1 {
		t.Fatalf("int option: %v", err)
	}
	if err := f.FromMap(map[string]interface{}{"default_storage_class": float64(2)}); !errors.Is(err, services.ErrRestrictionDissatisfied) || f.DefaultStorageClass != 1 {
		t.Fatal("unexpected numeric conversion")
	}
}
