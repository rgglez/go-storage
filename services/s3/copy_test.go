package s3

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

func TestCopyRequest(t *testing.T) {
	isolateAWSConfig(t)
	store, err := NewStorager(pairs.WithName("test-bucket"), pairs.WithCredential("hmac:test:fake"),
		pairs.WithLocation("us-east-1"), pairs.WithWorkDir("/data/"),
		WithDefaultStorageClass("STANDARD_IA"), WithDefaultServerSideEncryption("AES256"),
		WithDefaultStoragePairs(types.DefaultStoragePairs{Copy: []types.Pair{WithExpectedBucketOwner("owner")}}))
	if err != nil {
		t.Fatal(err)
	}
	s := store.(*Storage)
	c := &captureClient{body: "<CopyObjectResult/>"}
	s.service = captureRequests(s.service, c)
	if err := store.Copy("a/á +%?#", "to +"); err != nil {
		t.Fatal(err)
	}
	if !store.Features().Copy || c.request.Method != http.MethodPut || c.request.URL.Path != "/data/to +" {
		t.Fatal("expected a server-side PUT to the destination")
	}
	for header, want := range map[string]string{
		"X-Amz-Copy-Source":                  "test-bucket/data/a/%C3%A1%20%2B%25%3F%23",
		"X-Amz-Storage-Class":                "STANDARD_IA",
		"X-Amz-Server-Side-Encryption":       "AES256",
		"X-Amz-Expected-Bucket-Owner":        "owner",
		"X-Amz-Source-Expected-Bucket-Owner": "owner",
	} {
		if got := c.request.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if err := store.CopyWithContext(context.Background(), "/root", "/dest", WithStorageClass("STANDARD"), WithServerSideEncryption("aws:kms")); err != nil {
		t.Fatal(err)
	}
	h := c.request.Header
	if h.Get("X-Amz-Copy-Source") != "test-bucket/root" || c.request.URL.Path != "/dest" || h.Get("X-Amz-Storage-Class") != "STANDARD" || h.Get("X-Amz-Server-Side-Encryption") != "aws:kms" {
		t.Fatal("incorrect absolute path or override")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := store.CopyWithContext(ctx, "a", "b"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled copy: %v", err)
	}
}
