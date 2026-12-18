package s3

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func TestFactoryIsolation(t *testing.T) {
	first, err := services.NewFactoryFromString("s3://hmac:test:fake@http:localhost:1/first/data/", pairs.WithEnableVirtualLink(), pairs.WithEnableVirtualDir())
	if err != nil {
		t.Fatal(err)
	}
	original := *first.(*Factory)
	if original.Name != "first" || original.Credential == "" || original.WorkDir != "/data/" || original.Endpoint == "" {
		t.Fatal("invalid fixture")
	}
	second, err := services.NewFactory(Type, pairs.WithName("second"))
	if err != nil {
		t.Fatal(err)
	}
	if first == second || *first.(*Factory) != original || *second.(*Factory) != (Factory{Name: "second"}) {
		t.Fatal("factories shared configuration")
	}
}

func TestConcurrentFactories(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			f, err := services.NewFactory(Type, pairs.WithName(name), pairs.WithWorkDir("/"+name))
			if err != nil {
				t.Error(err)
				return
			}
			if *f.(*Factory) != (Factory{Name: name, WorkDir: "/" + name}) {
				t.Error("unexpected configuration")
			}
		}(fmt.Sprint(i))
	}
	wg.Wait()
}

func TestDisabledOperations(t *testing.T) {
	s := &Storage{}
	if !errors.Is(s.Copy("a", "b"), types.ErrNotImplemented) {
		t.Error("Copy must report unsupported operation")
	}
	if _, err := s.QuerySignHTTPDelete("a", 0); !errors.Is(err, types.ErrNotImplemented) {
		t.Error("public signature should be disabled")
	}
	if _, err := s.querySignHTTPDelete(context.Background(), "a", 0, pairStorageQuerySignHTTPDelete{}); !errors.Is(err, services.ErrCapabilityInsufficient) {
		t.Error("unexpected internal capability error")
	}
}

func isolateAWSConfig(t *testing.T) {
	t.Helper()
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_CONFIG_FILE", t.TempDir()+"/config")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", t.TempDir()+"/credentials")
}

func TestVirtualFeatures(t *testing.T) {
	isolateAWSConfig(t)
	for _, enabled := range []bool{true, false} {
		opts := []types.Pair{pairs.WithCredential("hmac:test:fake"), pairs.WithName("audit")}
		if enabled {
			opts = append(opts, pairs.WithEnableVirtualDir(), pairs.WithEnableVirtualLink())
		}
		s, err := services.NewStorager(Type, opts...)
		if err != nil {
			t.Fatal(err)
		}
		if s.Features().VirtualDir != enabled || s.Features().VirtualLink != enabled {
			t.Errorf("expected virtual features %v", enabled)
		}
		if got := s.Create("dir", pairs.WithObjectMode(types.ModeDir)); (got != nil) != enabled {
			t.Errorf("unexpected virtual directory, enabled=%v", enabled)
		}
	}
}

func TestMapConstructors(t *testing.T) {
	isolateAWSConfig(t)
	opts := map[string]interface{}{
		"credential": "hmac:test:fake", "endpoint": "http:127.0.0.1:1",
		"location": "us-east-1", "name": "from-map", "work_dir": "/data/",
		"force_path_style": true, "enable_virtual_dir": true, "default_storage_class": "STANDARD",
	}
	svc, err := services.NewServicerFromMap(Type, opts, pairs.WithWorkDir("/service/"))
	if err != nil {
		t.Fatal(err)
	}
	f := svc.(*Service).f
	if f.WorkDir != "/service/" || f.Name != "from-map" || !f.ForcePathStyle || f.DefaultStorageClass != "STANDARD" || f.Endpoint != opts["endpoint"] || f.Location != opts["location"] {
		t.Fatal("service configuration mismatch")
	}
	store, err := services.NewStoragerFromMap(Type, opts, pairs.WithName("override"))
	if err != nil {
		t.Fatal(err)
	}
	meta := store.Metadata()
	if meta.Name != "override" || meta.WorkDir != "/data/" || !store.Features().VirtualDir {
		t.Fatal("storage configuration mismatch")
	}
}

func TestMapConstructorErrors(t *testing.T) {
	invalid := map[string]interface{}{"name": false}
	if svc, err := services.NewServicerFromMap(Type, invalid, pairs.WithName("override")); svc != nil || !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal("override hid invalid map")
	}
	if store, err := services.NewStoragerFromMap(Type, nil, types.Pair{Key: "force_path_style", Value: "true"}); store != nil || !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal("invalid explicit type accepted")
	}
	if store, err := services.NewStoragerFromMap(Type, map[string]interface{}{"size": 1}); store != nil || !errors.Is(err, services.ErrCapabilityInsufficient) {
		t.Fatal("operation option accepted as a factory option")
	}
}

func TestMapInitializationFailure(t *testing.T) {
	isolateAWSConfig(t)
	opts := map[string]interface{}{"credential": "invalid"}
	var initErr services.InitError
	if svc, err := services.NewServicerFromMap(Type, opts); svc != nil || !errors.As(err, &initErr) {
		t.Error("expected a nil service and provider initialization error")
	}
	if store, err := services.NewStoragerFromMap(Type, opts); store != nil || !errors.As(err, &initErr) {
		t.Error("expected nil storage and provider initialization error")
	}
}

func TestStringConstructors(t *testing.T) {
	isolateAWSConfig(t)
	const conn = "s3://my-bucket/data/?credential=hmac:ACCESS:SECRET&location=us-east-1"
	got, err := services.NewFactoryFromString(conn)
	if err != nil {
		t.Fatal(err)
	}
	want := Factory{Name: "my-bucket", WorkDir: "/data/", Credential: "hmac:ACCESS:SECRET", Location: "us-east-1"}
	if *got.(*Factory) != want {
		t.Fatal("documented S3 connection parsed incorrectly")
	}
	store, err := services.NewStoragerFromString(conn, pairs.WithName("override"))
	if err != nil {
		t.Fatal(err)
	}
	if meta := store.Metadata(); meta.Name != "override" || meta.WorkDir != "/data/" {
		t.Fatal("unexpected storage metadata")
	}
	srv, err := services.NewServicerFromString("s3://my-bucket/uploads/?credential=hmac:ACCESS:SECRET&endpoint=https://nyc3.digitaloceanspaces.com&location=nyc3&force_path_style=true", pairs.WithLocation("override"))
	if err != nil {
		t.Fatal(err)
	}
	f := srv.(*Service).f
	if f.Endpoint != "https://nyc3.digitaloceanspaces.com" || f.Name != "my-bucket" || f.WorkDir != "/uploads/" || !f.ForcePathStyle || f.Location != "override" {
		t.Fatal("unexpected S3-compatible service configuration")
	}
}
