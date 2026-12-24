// Copyright The go-storage Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package us3

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
)

type transport func(*http.Request) *http.Response

func (fn transport) RoundTrip(r *http.Request) (*http.Response, error) {
	resp := fn(r)
	resp.Request = r
	return resp, nil
}

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}
}

func fixture(t *testing.T, fn transport) (*Service, *Storage) {
	t.Helper()
	srv, st, err := New(pairs.WithCredential("hmac:public:secret"), pairs.WithEndpoint("https://cn-bj.ufileos.com"), pairs.WithName("my-bucket"), pairs.WithWorkDir("/data/"), WithProject("org-1"))
	if err != nil {
		t.Fatal(err)
	}
	srv.(*Service).client.http.Transport = fn
	return srv.(*Service), st.(*Storage)
}

func TestManagementSignature(t *testing.T) {
	// Published test vector at https://www.ucloud-global.com/en/docs/api/summary/signature
	q := url.Values{"Action": {"DescribeUHostInstance"}, "Region": {"cn-bj2"}, "Limit": {"10"}, "PublicKey": {"someone@example.com1296235120854146120"}}
	if signature(q, "46f09bb9fab4f12dfc160dae12273d5332b5debe") != "4201919d267504385deb93af19e0197870fed36b" {
		t.Fatal("signature mismatch")
	}
}

func TestServicer(t *testing.T) {
	created := ""
	srv, _ := fixture(t, func(r *http.Request) *http.Response {
		if r.Method != "POST" || r.URL.String() != "https://api.ucloud.cn/" || r.ParseForm() != nil {
			t.Fatal("invalid management request")
		}
		q := r.PostForm
		sig := q.Get("Signature")
		q.Del("Signature")
		if q.Get("Region") != "cn-bj" || q.Get("PublicKey") != "public" || q.Get("ProjectId") != "org-1" || sig != signature(q, "secret") {
			t.Fatal("bad management credentials")
		}
		name := q.Get("BucketName")
		switch q.Get("Action") {
		case "CreateBucket":
			if q.Get("Type") != "private" || name == "" {
				t.Fatal("expected a private bucket")
			}
			created = name
		case "DeleteBucket":
			if name != created {
				t.Fatal("wrong bucket")
			}
			created = ""
		case "DescribeBucket":
			if name != "" && name != created {
				return response(200, `{"RetCode":15010}`)
			}
			items := []bucket{{created}}
			if name == "" {
				if q.Get("Limit") != "20" {
					t.Fatal("wrong limit")
				}
				switch q.Get("Offset") {
				case "0":
					items = nil
					for i := 0; i < 20; i++ {
						items = append(items, bucket{fmt.Sprintf("other-%d", i)})
					}
				case "20":
				default:
					t.Fatal("wrong offset")
				}
			}
			data, _ := json.Marshal(items)
			return response(200, `{"RetCode":0,"DataSet":`+string(data)+"}")
		default:
			t.Fatal("unknown action")
		}
		return response(200, `{"RetCode":0}`)
	})
	tests.TestServicer(t, srv)
}

func TestBucketFailures(t *testing.T) {
	for body, want := range map[string]error{
		`{"RetCode":15014}`: services.ErrRestrictionDissatisfied,
		`{"RetCode":15023}`: services.ErrRestrictionDissatisfied,
		`{"RetCode":15037}`: services.ErrPermissionDenied,
		`{"RetCode":15039}`: nil,
		`{}`:                services.ErrUnexpected,
	} {
		srv, _ := fixture(t, func(r *http.Request) *http.Response { return response(200, body) })
		if err := srv.Delete("my-bucket"); !errors.Is(err, want) {
			t.Errorf("delete %s: %v", body, err)
		}
	}
}

func TestResumeBuckets(t *testing.T) {
	s, _ := fixture(t, func(r *http.Request) *http.Response {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		switch r.PostForm.Get("Offset") {
		case "0":
			var items []bucket
			for i := range bucketPageSize {
				items = append(items, bucket{fmt.Sprintf("item-%d", i)})
			}
			data, _ := json.Marshal(items)
			return response(200, `{"RetCode":0,"DataSet":`+string(data)+"}")
		case "20":
			return response(200, `{"RetCode":0,"DataSet":[{"BucketName":"last"}]}`)
		default:
			t.Fatal("wrong offset")
			return nil
		}
	})
	it, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	for i := range bucketPageSize {
		if _, err = it.Next(); err != nil || (it.ContinuationToken() != "") != (i == bucketPageSize-1) {
			t.Fatalf("item %d: %v", i, err)
		}
	}
	it, err = s.List(pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	if st, err := it.Next(); err != nil || st.Metadata().Name != "last" || it.ContinuationToken() != "" {
		t.Fatal(st, err)
	}
}
