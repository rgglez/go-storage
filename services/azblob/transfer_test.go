package azblob

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Azure/azure-pipeline-go/pipeline"
	"github.com/Azure/azure-storage-blob-go/azblob"
	"github.com/google/uuid"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func TestTransferFeatures(t *testing.T) {
	s, err := NewStorager(pairs.WithCredential("hmac:test:dGVzdA=="), pairs.WithName("test"), pairs.WithEndpoint("http:127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}
	f := s.Features()
	if !f.CreateBlock || !f.WriteBlock || !f.ListBlock || !f.CombineBlock || !f.CreatePage || !f.WritePage {
		t.Fatal("missing block or page operations")
	}
	if !f.Copy || !f.CreateMultipart || !f.WriteMultipart || !f.ListMultipart || !f.CompleteMultipart {
		t.Fatal("missing copy or multipart operations")
	}
}

func fakePipeline(fn pipeline.PolicyFunc) pipeline.Pipeline {
	sender := pipeline.FactoryFunc(func(pipeline.Policy, *pipeline.PolicyOptions) pipeline.PolicyFunc { return fn })
	return azblob.NewPipeline(azblob.NewAnonymousCredential(), azblob.PipelineOptions{
		HTTPSender: sender, Retry: azblob.RetryOptions{MaxTries: 1},
	})
}

func fakeStore(fn pipeline.PolicyFunc) *Storage {
	u := url.URL{Scheme: "https", Host: "test.invalid", Path: "/bucket"}
	return &Storage{bucket: azblob.NewContainerURL(u, fakePipeline(fn)), workDir: "/work/"}
}

func response(code int, h http.Header, body string) pipeline.Response {
	return pipeline.NewHTTPResponse(&http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(body))})
}

func TestCopyStatus(t *testing.T) {
	for _, tc := range []struct {
		name, id, status string
		ok               bool
	}{
		{"success", "first", "success", true},
		{"failed", "first", "failed", false},
		{"aborted", "first", "aborted", false},
		{"superseded", "other", "success", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			s := fakeStore(func(ctx context.Context, r pipeline.Request) (pipeline.Response, error) {
				calls++
				if r.URL.Path != "/bucket/work/dst" {
					t.Fatal(r.URL.Path)
				}
				h := make(http.Header)
				switch calls {
				case 1:
					if r.Method != "PUT" || r.Header.Get("x-ms-copy-source") != "https://test.invalid/bucket/src" || r.Header.Get("x-ms-access-tier") != "Cool" {
						t.Fatal("incorrect copy request")
					}
					h.Set("x-ms-copy-id", "first")
					h.Set("x-ms-copy-status", "pending")
					return response(202, h, ""), nil
				case 2:
					if r.Method != "HEAD" {
						t.Fatal(r.Method)
					}
					h.Set("x-ms-copy-id", tc.id)
					h.Set("x-ms-copy-status", tc.status)
					return response(200, h, ""), nil
				default:
					t.Fatal("unexpected request")
					return nil, nil
				}
			})
			if err := s.Copy("/src", "dst", WithAccessTier("Cool")); (err == nil) != tc.ok || calls != 2 {
				t.Fatalf("copy: %v, calls %d", err, calls)
			}
		})
	}
}

func TestCopyCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	s := fakeStore(func(context.Context, pipeline.Request) (pipeline.Response, error) {
		calls++
		cancel()
		return response(202, http.Header{"X-Ms-Copy-Id": {"pending"}, "X-Ms-Copy-Status": {"pending"}}, ""), nil
	})
	if err := s.CopyWithContext(ctx, "a", "b"); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("%d calls, %v", calls, err)
	}
	if err := s.CopyWithContext(ctx, "a", "b"); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("pre-canceled: %d calls, %v", calls, err)
	}
}

func TestStageNames(t *testing.T) {
	id := uuid.NewString()
	for _, key := range []string{"a", "ab", "nested/á+ #%.txt"} {
		name, err := stagingKey(key, id)
		if err != nil {
			t.Fatal(err)
		}
		if k, u, ok := parseStage(name); !ok || k != key || u != id {
			t.Fatal("stage name did not round trip")
		}
	}
	for _, name := range []string{"a/b", stagingPrefix + "bad", stagingPrefix + "x." + id, stagingPrefix + "YQ.invalid"} {
		if _, _, ok := parseStage(name); ok {
			t.Fatalf("accepted %q", name)
		}
	}
	for _, index := range []int{0, 1, 49999} {
		tag := blockID(id, index)
		if len(tag) != len(blockID(id, 0)) {
			t.Fatal("inconsistent block ID lengths")
		}
		if got, err := blockIndex(id, tag); err != nil || got != index {
			t.Fatalf("index %d: %v", got, err)
		}
		if _, err := blockIndex(uuid.NewString(), tag); err == nil {
			t.Fatal("accepted a foreign block")
		}
	}
}

func TestMultipartValidation(t *testing.T) {
	s := fakeStore(func(context.Context, pipeline.Request) (pipeline.Response, error) {
		t.Fatal("unexpected HTTP request")
		return nil, nil
	})
	id := uuid.NewString()
	o := s.Create("key", pairs.WithMultipartID(id))
	if _, err := s.ListMultipart(s.Create("key")); !errors.Is(err, services.ErrObjectModeInvalid) {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "../other", id + "/private"} {
		if err := s.Delete("key", pairs.WithMultipartID(bad)); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		index int
		size  int64
	}{{-1, 1}, {azblob.BlockBlobMaxBlocks, 1}, {0, -1}, {0, maxPartSize + 1}} {
		if _, _, err := s.WriteMultipart(o, strings.NewReader("x"), tc.size, tc.index); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Fatal(err)
		}
	}
	if _, _, err := s.WriteMultipart(o, nil, 1, 0); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if _, _, err := s.WriteMultipart(o, nil, 0, 0, pairs.WithContentMd5("bad")); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	p := &types.Part{Index: 0, ETag: blockID(id, 0)}
	for _, parts := range [][]*types.Part{nil, {nil}, {p, p}, {{Index: 1, ETag: p.ETag}}, {{ETag: blockID(uuid.NewString(), 0)}}} {
		if err := s.CompleteMultipart(o, parts); !errors.Is(err, services.ErrRestrictionDissatisfied) || !o.Mode.IsPart() {
			t.Fatal(err)
		}
	}
}

func TestFailedPublishKeepsSession(t *testing.T) {
	id := uuid.NewString()
	part := &types.Part{Index: 0, ETag: blockID(id, 0)}
	calls := 0
	s := fakeStore(func(ctx context.Context, r pipeline.Request) (pipeline.Response, error) {
		calls++
		h := make(http.Header)
		switch calls {
		case 1:
			if r.Method != "HEAD" {
				t.Fatal(r.Method)
			}
			h.Set("ETag", `"initial"`)
			return response(200, h, ""), nil
		case 2:
			if r.URL.Query().Get("comp") != "blocklist" || r.Header.Get("If-Match") != `"initial"` {
				t.Fatal("unconditional commit")
			}
			h.Set("ETag", `"assembled"`)
			return response(201, h, ""), nil
		case 3:
			if r.Header.Get("x-ms-source-if-match") != `"assembled"` {
				t.Fatal("unconditional publish")
			}
			h.Set("x-ms-copy-status", "failed")
			return response(202, h, ""), nil
		case 4:
			if r.Method != "GET" || r.URL.Query().Get("blocklisttype") != "all" {
				t.Fatal("expected listing after failed publish")
			}
			xml := "<BlockList><CommittedBlocks><Block><Name>" + part.ETag + "</Name><Size>4</Size></Block></CommittedBlocks></BlockList>"
			return response(200, h, xml), nil
		default:
			t.Fatal("unexpected request")
			return nil, nil
		}
	})
	o := s.Create("key", pairs.WithMultipartID(id))
	if err := s.CompleteMultipart(o, []*types.Part{part}); err == nil || !o.Mode.IsPart() || o.Mode.IsRead() {
		t.Fatalf("failed completion: %v", err)
	}
	it, err := s.ListMultipart(o)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := it.Next(); err != nil || p.ETag != part.ETag || p.Size != 4 {
		t.Fatalf("lost part: %v", err)
	}
}

func TestStageVisibility(t *testing.T) {
	id := uuid.NewString()
	stage, err := stagingKey("key", id)
	if err != nil {
		t.Fatal(err)
	}
	s := fakeStore(func(ctx context.Context, r pipeline.Request) (pipeline.Response, error) {
		item := func(key string) string {
			return "<Blob><Name>" + key + "</Name><Properties><Content-Length>0</Content-Length></Properties></Blob>"
		}
		var results string
		switch {
		case r.URL.Query().Get("prefix") == stagingPrefix:
			results = item(stage)
		case r.URL.Query().Get("delimiter") == "/":
			results = "<BlobPrefix><Name>" + stagingPrefix + "</Name></BlobPrefix>" + item("public")
		default:
			results = item(stage) + item("public")
		}
		return response(200, http.Header{"Content-Type": {"application/xml"}}, "<EnumerationResults><Blobs>"+results+"</Blobs><NextMarker/></EnumerationResults>"), nil
	})
	s.workDir = "/"
	for _, mode := range []types.ListMode{types.ListModePrefix, types.ListModeDir, types.ListModePart} {
		it, err := s.List("", pairs.WithListMode(mode))
		if err != nil {
			t.Fatal(err)
		}
		o, err := it.Next()
		if err != nil {
			t.Fatal(err)
		}
		if mode.IsPart() {
			if !o.Mode.IsPart() || o.Path != "key" || o.MustGetMultipartID() != id {
				t.Fatal("missing pending upload")
			}
		} else if o.Path != "public" {
			t.Fatal("staging blob leaked into listing")
		}
		if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
			t.Fatal("extra entry in listing")
		}
	}
}
