package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
)

func TestFactoryFromMap(t *testing.T) {
	f := Factory{Name: "original", DisableURICleaning: true}
	for _, m := range []map[string]interface{}{nil, {}, {"disable_uri_cleaning": false, "credential": "test", "default_storage_class": "cold"}} {
		if err := f.FromMap(m); err != nil {
			t.Fatal(err)
		}
	}
	if f != (Factory{Name: "original", Credential: "test", DefaultStorageClass: "cold"}) {
		t.Fatal("missing, false or default option applied incorrectly")
	}
	opts := map[string]interface{}{"name": "bucket", "work_dir": "/data/"}
	got, err := services.NewFactoryFromMap(Type, opts, pairs.WithName("first"), pairs.WithName("last"))
	if err != nil {
		t.Fatal(err)
	}
	if *got.(*Factory) != (Factory{Name: "last", WorkDir: "/data/"}) || opts["name"] != "bucket" {
		t.Fatal("explicit pairs must override the map without modifying it")
	}
}

func TestFactoryFromMapErrors(t *testing.T) {
	const secret = "private-value"
	for _, tt := range []struct {
		key   string
		value interface{}
		want  error
	}{
		{"unknown", secret, services.ErrCapabilityInsufficient},
		{"Name", secret, services.ErrCapabilityInsufficient},
		{"storage_class", secret, services.ErrCapabilityInsufficient},
		{"disable_uri_cleaning", secret, services.ErrRestrictionDissatisfied},
		{"credential", []string{secret}, services.ErrRestrictionDissatisfied},
		{"endpoint", nil, services.ErrRestrictionDissatisfied},
	} {
		t.Run(tt.key, func(t *testing.T) {
			initial := Factory{WorkDir: "original"}
			f := initial
			err := f.FromMap(map[string]interface{}{"work_dir": "modified", tt.key: tt.value})
			if !errors.Is(err, tt.want) || !strings.Contains(err.Error(), tt.key) || strings.Contains(err.Error(), secret) {
				t.Fatal("expected a key-specific error without the option value")
			}
			if f != initial {
				t.Fatal("invalid map partially changed the factory")
			}
		})
	}
}
