package obs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/huaweicloud/huaweicloud-sdk-go-obs/obs"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func xmlResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": {"application/xml"}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestMultipartRequests(t *testing.T) {
	var progress bytes.Buffer
	s := testStore(t, func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if r.URL.Path != "/bucket/work/key" {
			t.Fatal(r.URL.Path)
		}
		if r.Method == "POST" && q.Has("uploads") {
			if r.Header.Get("Content-Type") != "text/plain" || r.Header.Get("X-Amz-Storage-Class") != "STANDARD" {
				t.Fatal("missing multipart defaults")
			}
			return xmlResponse(200, "<InitiateMultipartUploadResult><UploadId>abc</UploadId></InitiateMultipartUploadResult>"), nil
		}
		if q.Get("uploadId") != "abc" {
			t.Fatal("missing upload ID")
		}
		switch r.Method {
		case "PUT":
			data, err := io.ReadAll(r.Body)
			if err != nil || string(data) != "abc" || q.Get("partNumber") != "1" || r.ContentLength != 3 || r.Header.Get("Content-MD5") != "kAFQmDzST7DWlj99KOF/cg==" {
				t.Fatalf("incorrect upload of part: %q, %v", data, err)
			}
			resp := xmlResponse(200, "")
			resp.Header.Set("ETag", `"a&b"`)
			return resp, nil
		case "POST":
			b, err := io.ReadAll(r.Body)
			if err != nil || !bytes.Contains(b, []byte("<PartNumber>1</PartNumber>")) || !bytes.Contains(b, []byte("a&amp;b")) {
				t.Fatalf("completion payload: %s, %v", b, err)
			}
			return xmlResponse(403, "<Error><Code>AccessDenied</Code></Error>"), nil
		case "DELETE":
			return xmlResponse(404, "<Error><Code>NoSuchUpload</Code></Error>"), nil
		default:
			t.Fatal("unexpected HTTP method")
			return nil, nil
		}
	}, WithDefaultStorageClass("STANDARD"), pairs.WithDefaultContentType("text/plain"),
		pairs.WithDefaultIoCallback(func(p []byte) { progress.Write(p) }))
	o, err := s.CreateMultipart("key")
	if err != nil || o.ID != "work/key" || o.Path != "key" || !o.Mode.IsPart() {
		t.Fatalf("initiate: %v", err)
	}
	src := strings.NewReader("abcdef")
	n, p, err := s.WriteMultipart(o, src, 3, 0, pairs.WithContentMd5("kAFQmDzST7DWlj99KOF/cg=="))
	if err != nil || n != 3 || p.Index != 0 || src.Len() != 3 || progress.String() != "abc" {
		t.Fatalf("write: %d %v", n, err)
	}
	if err = s.CompleteMultipart(o, []*types.Part{p}); !errors.Is(err, services.ErrPermissionDenied) || !o.Mode.IsPart() || o.Mode.IsRead() {
		t.Fatalf("failed completion must preserve the pending upload: %v", err)
	}
	if err = s.Delete(o.Path, pairs.WithMultipartID(o.MustGetMultipartID())); err != nil {
		t.Fatal(err)
	}
}

func TestMultipartPages(t *testing.T) {
	s := testStore(t, func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if q.Has("uploads") {
			if q.Get("prefix") != "work/dir/" {
				t.Fatal("wrong prefix")
			}
			if !q.Has("key-marker") {
				return xmlResponse(200, `<ListMultipartUploadsResult><IsTruncated>true</IsTruncated><NextKeyMarker>work/dir/a</NextKeyMarker><NextUploadIdMarker>first</NextUploadIdMarker><Upload><Key>work/dir/a</Key><UploadId>first</UploadId></Upload></ListMultipartUploadsResult>`), nil
			}
			if q.Get("key-marker") != "work/dir/a" || q.Get("upload-id-marker") != "first" {
				t.Fatal("wrong upload markers")
			}
			return xmlResponse(200, `<ListMultipartUploadsResult><Upload><Key>work/dir/a</Key><UploadId>second</UploadId></Upload></ListMultipartUploadsResult>`), nil
		}
		if q.Get("uploadId") != "second" || r.URL.Path != "/bucket/work/dir/a" {
			t.Fatal("wrong upload")
		}
		if !q.Has("part-number-marker") {
			return xmlResponse(200, `<ListPartsResult><IsTruncated>true</IsTruncated><NextPartNumberMarker>2</NextPartNumberMarker><Part><PartNumber>2</PartNumber><ETag>a</ETag><Size>10</Size></Part></ListPartsResult>`), nil
		}
		if q.Get("part-number-marker") != "2" {
			t.Fatal("wrong part number marker")
		}
		return xmlResponse(200, `<ListPartsResult><Part><PartNumber>3</PartNumber><ETag>b</ETag><Size>11</Size></Part></ListPartsResult>`), nil
	})
	it, err := s.List("dir/", pairs.WithListMode(types.ListModePart))
	if err != nil {
		t.Fatal(err)
	}
	var o *types.Object
	for _, id := range []string{"first", "second"} {
		o, err = it.Next()
		if err != nil || o.Path != "dir/a" || o.ID != "work/dir/a" || !o.Mode.IsPart() || o.MustGetMultipartID() != id {
			t.Fatalf("upload %s: %v", id, err)
		}
		if id == "first" {
			token := it.ContinuationToken()
			if token == "" {
				t.Fatal("missing checkpoint")
			}
			it, err = s.List("dir/", pairs.WithListMode(types.ListModePart), pairs.WithContinuationToken(token))
			if err != nil {
				t.Fatal(err)
			}
		} else if it.ContinuationToken() != "" {
			t.Fatal("unexpected checkpoint on final page")
		}
	}
	if _, err := it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal(err)
	}
	parts, err := s.ListMultipart(o)
	if err != nil {
		t.Fatal(err)
	}
	for i, tag := range []string{"a", "b"} {
		p, err := parts.Next()
		if err != nil || p.Index != i+1 || p.Size != int64(10+i) || p.ETag != tag {
			t.Fatalf("part %d: %v", i, err)
		}
		if i == 0 {
			token := parts.ContinuationToken()
			if token == "" {
				t.Fatal("missing checkpoint")
			}
			parts, err = s.ListMultipart(o, pairs.WithContinuationToken(token))
			if err != nil {
				t.Fatal(err)
			}
		} else if parts.ContinuationToken() != "" {
			t.Fatal("unexpected checkpoint on final page")
		}
	}
	if _, err := parts.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal(err)
	}
}

func TestMultipartMissingMarker(t *testing.T) {
	s := testStore(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Has("uploads") {
			return xmlResponse(200, `<ListMultipartUploadsResult><IsTruncated>true</IsTruncated></ListMultipartUploadsResult>`), nil
		}
		return xmlResponse(200, `<ListPartsResult><IsTruncated>true</IsTruncated></ListPartsResult>`), nil
	})
	it, err := s.List("", pairs.WithListMode(types.ListModePart))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := it.Next(); !errors.Is(err, io.ErrNoProgress) {
		t.Fatal(err)
	}
	parts, err := s.ListMultipart(s.Create("key", pairs.WithMultipartID("id")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parts.Next(); !errors.Is(err, io.ErrNoProgress) {
		t.Fatal(err)
	}
}

func TestMultipartValidation(t *testing.T) {
	s := testStore(t, func(*http.Request) (*http.Response, error) { t.Fatal("unexpected HTTP request"); return nil, nil })
	m := s.Metadata()
	if m.MustGetMultipartNumberMaximum() != obs.MAX_PART_NUM || m.MustGetMultipartSizeMaximum() != obs.MAX_PART_SIZE || m.MustGetMultipartSizeMinimum() != obs.MIN_PART_SIZE {
		t.Fatal("incorrect multipart limits")
	}
	o := s.Create("key", pairs.WithMultipartID("id"))
	if _, err := s.ListMultipart(s.Create("key")); !errors.Is(err, services.ErrObjectModeInvalid) {
		t.Fatal(err)
	}
	if err := s.Delete("key", pairs.WithMultipartID("")); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		index int
		size  int64
	}{{-1, 1}, {obs.MAX_PART_NUM, 1}, {0, -1}, {0, obs.MAX_PART_SIZE + 1}} {
		if _, _, err := s.WriteMultipart(o, strings.NewReader("a"), tc.size, tc.index); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Fatal(err)
		}
	}
	part := &types.Part{Index: 0, ETag: "tag"}
	for _, parts := range [][]*types.Part{nil, {nil}, {part, part}, {{Index: 0}}, {{Index: -1, ETag: "tag"}}} {
		if err := s.CompleteMultipart(o, parts); !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.CreateMultipartWithContext(ctx, "key"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, _, err := s.WriteMultipartWithContext(ctx, o, nil, 0, 0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := s.CompleteMultipartWithContext(ctx, o, []*types.Part{part}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestMultipartIncompleteResponses(t *testing.T) {
	s := testStore(t, func(r *http.Request) (*http.Response, error) {
		if r.Body != nil {
			if _, err := io.Copy(io.Discard, r.Body); err != nil {
				t.Fatal(err)
			}
		}
		return xmlResponse(200, ""), nil
	})
	if o, err := s.CreateMultipart("key"); err == nil || o != nil {
		t.Fatal("accepted a missing upload ID")
	}
	o := s.Create("key", pairs.WithMultipartID("id"))
	if n, p, err := s.WriteMultipart(o, strings.NewReader("ab"), 3, 0); !errors.Is(err, io.ErrUnexpectedEOF) || n != 2 || p != nil {
		t.Fatalf("short part: %d %v", n, err)
	}
	if _, p, err := s.WriteMultipart(o, strings.NewReader("abc"), 3, 0); err == nil || p != nil {
		t.Fatal("accepted a missing part ETag")
	}
}
