package main

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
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

func TestDefaultPairs(t *testing.T) {
	service := types.DefaultServicePairs{Delete: []types.Pair{pairs.WithLocation("region")}}
	storage := types.DefaultStoragePairs{Read: []types.Pair{pairs.WithSize(4)}}
	f, err := services.NewFactoryFromMap(Type, map[string]interface{}{"default_service_pairs": service}, WithDefaultStoragePairs(storage))
	if err != nil {
		t.Fatal(err)
	}
	service.Delete[0] = pairs.WithLocation("changed")
	storage.Read[0] = pairs.WithSize(40)
	srv, err := f.NewServicer()
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Delete("bucket"); err != nil {
		t.Fatal(err)
	}
	if got := srv.(*Service).Pairs; len(got) != 1 || got[0] != pairs.WithLocation("region") {
		t.Fatal("incorrect service defaults")
	}
	st, err := f.NewStorager()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := st.Read("file", io.Discard); err != nil || n != 4 {
		t.Fatalf("read size: %d, %v", n, err)
	}
	if n, err := st.Read("file", io.Discard, pairs.WithSize(0)); err != nil || n != 0 {
		t.Fatalf("explicit zero: %d, %v", n, err)
	}
	if err := f.WithPairs(pairs.WithDefaultStoragePairs(types.DefaultStoragePairs{})); err != nil {
		t.Fatal(err)
	}
	other, err := f.NewStorager()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := other.Read("file", io.Discard); err != nil || n != 0 {
		t.Fatal("defaults not cleared")
	}
	if n, err := st.Read("file", io.Discard); err != nil || n != 4 {
		t.Fatal("previous storage was modified")
	}
}

func TestInvalidDefaultPairs(t *testing.T) {
	for _, key := range []string{"default_service_pairs", "default_storage_pairs", "default_io_callback"} {
		if _, err := services.NewFactoryFromMap(Type, map[string]interface{}{key: "invalid"}); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Errorf("accepted invalid %s", key)
		}
		if _, err := services.NewFactoryFromString(Type + "://?" + key + "=invalid"); !errors.Is(err, services.ErrConnectionStringInvalid) {
			t.Errorf("accepted string for %s", key)
		}
	}
	for _, tt := range []struct {
		opt  types.Pair
		want error
	}{
		{types.Pair{Key: "size", Value: "bad"}, services.ErrRestrictionDissatisfied},
		{pairs.WithIoCallback(nil), services.ErrRestrictionDissatisfied},
		{pairs.WithLocation("region"), services.ErrCapabilityInsufficient},
	} {
		s, err := services.NewStorager(Type, pairs.WithDefaultStoragePairs(types.DefaultStoragePairs{Read: []types.Pair{tt.opt}}))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Read("file", io.Discard); !errors.Is(err, tt.want) {
			t.Errorf("unexpected default option error: %v", err)
		}
	}
}
