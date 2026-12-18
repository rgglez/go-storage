package qingstor

import (
	"errors"
	"testing"

	"github.com/rgglez/go-storage/v5/pkg/httpclient"
	"github.com/rgglez/go-storage/v5/services"
)

func TestFactoryMapHTTPClientOptions(t *testing.T) {
	opts := &httpclient.Options{}
	f := Factory{}
	if err := f.FromMap(map[string]interface{}{"http_client_options": opts}); err != nil || f.HTTPClientOptions != opts {
		t.Fatalf("HTTP client options: %v", err)
	}
	if err := f.FromMap(map[string]interface{}{"http_client_options": map[string]interface{}{}}); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal("unexpected map conversion")
	}
}

func TestFactoryStringHTTPClientOptions(t *testing.T) {
	f := Factory{}
	if err := f.FromString("bucket?http_client_options=value"); !errors.Is(err, services.ErrConnectionStringInvalid) {
		t.Fatal("expected rejection of pointer option in connection string")
	}
}

func TestFactoryContentTypeDefault(t *testing.T) {
	f := Factory{}
	if err := f.FromString("bucket?default_content_type=image/png"); err != nil {
		t.Fatal(err)
	}
	s := Storage{defaultPairs: f.storageDefaults()}
	opt, err := s.parsePairStorageWrite(s.defaultPairs.Write)
	if err != nil {
		t.Fatal(err)
	}
	input, err := s.formatPutObjectInput(10, opt)
	if err != nil || input.ContentType == nil || *input.ContentType != "image/png" {
		t.Fatal("default Content-Type missing from PUT input")
	}
}
