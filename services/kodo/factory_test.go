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

func TestFactoryStringInt(t *testing.T) {
	f := Factory{}
	if err := f.FromString("bucket/data/?default_storage_class=2"); err != nil || f.DefaultStorageClass != 2 {
		t.Fatalf("int option: %v", err)
	}
	if err := f.FromString("other?default_storage_class=bad"); !errors.Is(err, services.ErrConnectionStringInvalid) || f.Name != "bucket" || f.DefaultStorageClass != 2 {
		t.Fatal("invalid integer changed factory")
	}
}
