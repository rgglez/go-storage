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
