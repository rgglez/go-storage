package s3

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

type captureClient struct {
	request *http.Request
	header  http.Header
	body    string
}

func (c *captureClient) Do(req *http.Request) (*http.Response, error) {
	c.request = req
	return &http.Response{StatusCode: http.StatusOK, Header: c.header.Clone(), Body: io.NopCloser(strings.NewReader(c.body)), Request: req}, nil
}

// Capture requests after SDK serialization and signing, without a network.
func captureRequests(client *s3.Client, c *captureClient) *s3.Client {
	opts := client.Options()
	opts.HTTPClient = c
	return s3.New(opts)
}

func TestDefaultStorageClassRequest(t *testing.T) {
	isolateAWSConfig(t)
	store, err := NewStorager(pairs.WithCredential("hmac:test:fake"), pairs.WithName("test-bucket"), pairs.WithLocation("us-east-1"), WithDefaultStorageClass("STANDARD_IA"))
	if err != nil {
		t.Fatal(err)
	}
	s := store.(*Storage)
	c := &captureClient{}
	s.service = captureRequests(s.service, c)
	if _, err := s.Write("key", strings.NewReader("data"), 4); err != nil {
		t.Fatal(err)
	}
	if got := c.request.Header.Get("X-Amz-Storage-Class"); got != "STANDARD_IA" {
		t.Fatalf("PUT storage class %q, want STANDARD_IA", got)
	}
	if _, err := s.WriteWithContext(context.Background(), "key", strings.NewReader("data"), 4, WithStorageClass("STANDARD")); err != nil {
		t.Fatal(err)
	}
	if got := c.request.Header.Get("X-Amz-Storage-Class"); got != "STANDARD" {
		t.Errorf("override: %q", got)
	}
}

func TestDefaultPairsFromService(t *testing.T) {
	isolateAWSConfig(t)
	t.Setenv("AWS_REGION", "us-east-1")
	serviceDefaults := types.DefaultServicePairs{Delete: []types.Pair{WithExpectedBucketOwner("service-owner")}}
	storageDefaults := types.DefaultStoragePairs{
		Delete: []types.Pair{WithExpectedBucketOwner("storage-owner")},
		Write:  []types.Pair{WithStorageClass("STANDARD_IA"), WithServerSideEncryption("aws:kms"), WithServerSideEncryptionAwsKmsKeyID("test-key")},
	}
	srv, err := services.NewServicerFromString("s3://?credential=hmac:test:fake&location=us-east-1&default_storage_class=STANDARD&default_content_type=text/plain&default_server_side_encryption=AES256",
		pairs.WithDefaultServicePairs(serviceDefaults), WithDefaultStoragePairs(storageDefaults))
	if err != nil {
		t.Fatal(err)
	}
	// Changing caller-owned slices after construction must not change a request.
	serviceDefaults.Delete[0] = WithExpectedBucketOwner("changed")
	storageDefaults.Write[0] = WithStorageClass("changed")
	s := srv.(*Service)
	c := &captureClient{}
	s.service = captureRequests(s.service, c)
	if err := srv.Delete("test-bucket"); err != nil {
		t.Fatal(err)
	}
	if got := c.request.Header.Get("X-Amz-Expected-Bucket-Owner"); got != "service-owner" {
		t.Fatalf("service Delete owner: %q", got)
	}
	if err := srv.Delete("test-bucket", WithExpectedBucketOwner("override")); err != nil {
		t.Fatal(err)
	}
	if got := c.request.Header.Get("X-Amz-Expected-Bucket-Owner"); got != "override" {
		t.Fatalf("service Delete override: %q", got)
	}
	store, err := srv.Get("test-bucket")
	if err != nil {
		t.Fatal(err)
	}
	st := store.(*Storage)
	st.service = captureRequests(st.service, c)
	if err := st.Delete("key"); err != nil {
		t.Fatal(err)
	}
	if got := c.request.Header.Get("X-Amz-Expected-Bucket-Owner"); got != "storage-owner" {
		t.Fatalf("storage Delete owner: %q", got)
	}
	if _, err := store.Write("key", nil, 0); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"X-Amz-Storage-Class":                         "STANDARD_IA",
		"X-Amz-Server-Side-Encryption":                "aws:kms",
		"X-Amz-Server-Side-Encryption-Aws-Kms-Key-Id": "test-key",
		"Content-Type":                                "text/plain",
	} {
		if got := c.request.Header.Get(key); got != want {
			t.Errorf("PUT %s: got %q, want %q", key, got, want)
		}
	}
	if _, err := store.Write("key", nil, 0, WithStorageClass("GLACIER"), pairs.WithContentType("text/html")); err != nil {
		t.Fatal(err)
	}
	if c.request.Header.Get("X-Amz-Storage-Class") != "GLACIER" || c.request.Header.Get("Content-Type") != "text/html" {
		t.Fatal("explicit options did not override defaults")
	}
	// Signed writes have their own defaults and also inherit the shortcuts.
	req, err := store.QuerySignHTTPWrite("key", 4, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if req.Header.Get("X-Amz-Storage-Class") != "STANDARD" || req.Header.Get("X-Amz-Server-Side-Encryption") != "AES256" || req.Header.Get("X-Amz-Server-Side-Encryption-Aws-Kms-Key-Id") != "" {
		t.Fatal("signed PUT inherited Write-specific settings or lost global defaults")
	}
}

func TestCustomerKeyDefaults(t *testing.T) {
	isolateAWSConfig(t)
	key := []byte(strings.Repeat("a", 32))
	encoded := base64.StdEncoding.EncodeToString(key)
	options := []types.Pair{WithServerSideEncryptionCustomerAlgorithm(ServerSideEncryptionAes256), WithServerSideEncryptionCustomerKey(key)}
	store, err := services.NewStoragerFromMap(Type, map[string]interface{}{
		"credential": "hmac:test:fake", "name": "test-bucket", "location": "us-east-1",
		"default_storage_pairs": types.DefaultStoragePairs{Write: options, Read: options, QuerySignHTTPRead: options},
	})
	if err != nil {
		t.Fatal(err)
	}
	key[0] = 'b'
	s := store.(*Storage)
	c := &captureClient{}
	s.service = captureRequests(s.service, c)
	if _, err := store.Write("key", nil, 0); err != nil {
		t.Fatal(err)
	}
	put := c.request
	if _, err := store.Read("key", io.Discard); err != nil {
		t.Fatal(err)
	}
	req, err := store.QuerySignHTTPRead("key", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []*http.Request{put, c.request, req} {
		if r.Header.Get("X-Amz-Server-Side-Encryption-Customer-Algorithm") != "AES256" || r.Header.Get("X-Amz-Server-Side-Encryption-Customer-Key") != encoded || r.Header.Get("X-Amz-Server-Side-Encryption-Customer-Key-Md5") == "" {
			t.Errorf("incorrect %s encryption headers", r.Method)
		}
	}
}

func TestSharedOptionsDuringSigning(t *testing.T) {
	isolateAWSConfig(t)
	store, err := NewStorager(pairs.WithCredential("hmac:test:fake"), pairs.WithName("test-bucket"),
		pairs.WithLocation("us-east-1"), WithDefaultStorageClass("STANDARD_IA"))
	if err != nil {
		t.Fatal(err)
	}
	// Spare capacity belongs to the caller even when a slice is reused concurrently.
	opts := []types.Pair{pairs.WithContentType("text/plain"), pairs.WithName("sentinel")}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := store.QuerySignHTTPWrite("key", 4, time.Minute, opts[:1]...)
			if err != nil || r.Header.Get("X-Amz-Storage-Class") != "STANDARD_IA" {
				t.Error("incorrect signed request")
			}
		}()
	}
	wg.Wait()
	if opts[1] != pairs.WithName("sentinel") {
		t.Error("appending defaults overwrote caller options")
	}
}

func TestOptionalEncryptionMetadata(t *testing.T) {
	isolateAWSConfig(t)
	store, err := NewStorager(pairs.WithCredential("hmac:test:fake"), pairs.WithName("test-bucket"),
		pairs.WithLocation("us-east-1"), pairs.WithEnableVirtualDir(), pairs.WithEnableVirtualLink())
	if err != nil {
		t.Fatal(err)
	}
	s := store.(*Storage)
	c := &captureClient{header: make(http.Header)}
	s.service = captureRequests(s.service, c)
	operations := map[string]func() (*types.Object, error){
		"dir":       func() (*types.Object, error) { return s.CreateDir("dir") },
		"link":      func() (*types.Object, error) { return s.CreateLink("link", "target") },
		"multipart": func() (*types.Object, error) { return s.CreateMultipart("key") },
		"stat":      func() (*types.Object, error) { return s.Stat("key") },
	}
	for name, op := range operations {
		t.Run(name, func(t *testing.T) {
			c.header = make(http.Header)
			c.header.Set("Content-Length", "0")
			for _, enabled := range []bool{false, true} {
				if enabled {
					c.header.Set("X-Amz-Server-Side-Encryption-Bucket-Key-Enabled", "true")
					c.header.Set("X-Amz-Server-Side-Encryption", "aws:kms")
				}
				o, err := op()
				if err != nil {
					t.Fatal(err)
				}
				m := GetObjectSystemMetadata(o)
				if m.ServerSideEncryptionBucketKeyEnabled != enabled || m.ServerSideEncryption != c.header.Get("X-Amz-Server-Side-Encryption") {
					t.Errorf("wrong encryption metadata %+v", m)
				}
			}
		})
	}
}

func TestMultipartDefaults(t *testing.T) {
	isolateAWSConfig(t)
	store, err := NewStorager(pairs.WithName("test-bucket"), pairs.WithCredential("hmac:test:fake"),
		pairs.WithLocation("us-east-1"), WithDefaultStorageClass("STANDARD_IA"),
		pairs.WithDefaultContentType("text/plain"), WithDefaultServerSideEncryption("AES256"))
	if err != nil {
		t.Fatal(err)
	}
	s := store.(*Storage)
	c := &captureClient{}
	s.service = captureRequests(s.service, c)
	if _, err := store.CreateMultipart("key"); err != nil {
		t.Fatal(err)
	}
	h := c.request.Header
	if h.Get("X-Amz-Storage-Class") != "STANDARD_IA" || h.Get("Content-Type") != "text/plain" || h.Get("X-Amz-Server-Side-Encryption") != "AES256" {
		t.Fatal("multipart initiation lost storage class, content type or encryption")
	}
}

func TestServiceLocation(t *testing.T) {
	isolateAWSConfig(t)
	t.Setenv("AWS_REGION", "us-east-2")
	srv, err := NewServicer(pairs.WithCredential("hmac:test:fake"), pairs.WithLocation("us-east-1"),
		WithDefaultServicePairs(types.DefaultServicePairs{Get: []types.Pair{pairs.WithLocation("eu-west-1")}}))
	if err != nil {
		t.Fatal(err)
	}
	s := srv.(*Service)
	c := &captureClient{}
	s.service = captureRequests(s.service, c)
	for _, tc := range []struct {
		region string
		opts   []types.Pair
	}{{"eu-west-1", nil}, {"us-west-2", []types.Pair{pairs.WithLocation("us-west-2")}}} {
		st, err := srv.Get("test-bucket", tc.opts...)
		if err != nil || st.(*Storage).service.Options().Region != tc.region {
			t.Fatalf("Get: expected region %s, err %v", tc.region, err)
		}
	}
	st, err := srv.Create("test-bucket", pairs.WithLocation("eu-west-1"))
	if err != nil || st.(*Storage).service.Options().Region != "eu-west-1" || !strings.Contains(c.request.Header.Get("Authorization"), "/eu-west-1/s3/") {
		t.Fatalf("Create did not use requested region: %v", err)
	}
	if err := srv.Delete("test-bucket", pairs.WithLocation("us-west-2")); err != nil || !strings.Contains(c.request.Header.Get("Authorization"), "/us-west-2/s3/") {
		t.Fatalf("Delete did not use requested region: %v", err)
	}
	if err := srv.Delete("test-bucket"); err != nil || !strings.Contains(c.request.Header.Get("Authorization"), "/us-east-1/s3/") {
		t.Fatalf("lost factory region: %v", err)
	}
}
