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
package storj

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"storj.io/uplink"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/tests"
	"github.com/rgglez/go-storage/v5/types"
)

func serviceFixture(t *testing.T) *Service {
	t.Helper()
	grant, err := os.ReadFile("testdata/offline-grant.txt")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := NewServicer(pairs.WithCredential("apikey:"+strings.TrimSpace(string(grant))), pairs.WithWorkDir("/prefix/"))
	if err != nil {
		t.Fatal(err)
	}
	s := srv.(*Service)
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func TestService(t *testing.T) {
	s := serviceFixture(t)
	s.buckets = &fakeBuckets{}
	tests.TestServicer(t, s)
}

func TestInvalidWrite(t *testing.T) {
	// Invalid input must be rejected before accessing a project.
	st := &Storage{}
	callback := pairs.WithIoCallback(func([]byte) { t.Fatal("unexpected read") })
	for _, size := range []int64{-1, 1} {
		n, err := st.Write("key", nil, size, callback)
		if n != 0 || !errors.Is(err, services.ErrRestrictionDissatisfied) {
			t.Fatalf("size %d: wrote %d bytes, got %v", size, n, err)
		}
	}
}

type fakeBuckets struct {
	name    string
	failure error
}

func (b *fakeBuckets) CreateBucket(ctx context.Context, name string) (*uplink.Bucket, error) {
	if b.name == name {
		return nil, uplink.ErrBucketAlreadyExists
	}
	b.name = name
	return b.StatBucket(ctx, name)
}
func (b *fakeBuckets) StatBucket(ctx context.Context, name string) (*uplink.Bucket, error) {
	if b.failure != nil {
		return nil, b.failure
	}
	if b.name != name {
		return nil, uplink.ErrBucketNotFound
	}
	return &uplink.Bucket{Name: name}, nil
}
func (b *fakeBuckets) DeleteBucket(ctx context.Context, name string) (*uplink.Bucket, error) {
	v, err := b.StatBucket(ctx, name)
	if err == nil {
		b.name = ""
	}
	return v, err
}
func (b *fakeBuckets) listBuckets(ctx context.Context, cursor string) bucketIterator {
	if cursor == b.name {
		return &fakeIterator{err: b.failure}
	}
	return &fakeIterator{name: b.name, err: b.failure}
}

type fakeIterator struct {
	name string
	done bool
	err  error
}

func (it *fakeIterator) Next() bool {
	if it.done || it.name == "" {
		return false
	}
	it.done = true
	return true
}
func (it *fakeIterator) Item() *uplink.Bucket { return &uplink.Bucket{Name: it.name} }
func (it *fakeIterator) Err() error           { return it.err }

func TestBucketErrors(t *testing.T) {
	s := serviceFixture(t)
	b := &fakeBuckets{name: "existing"}
	s.buckets = b
	if _, err := s.Create(b.name); !errors.Is(err, uplink.ErrBucketAlreadyExists) {
		t.Fatal(err)
	}
	st, err := s.Get(b.name)
	if err != nil || st.Metadata().WorkDir != "/prefix/" || st.(*Storage).project != s.project {
		t.Fatal(st, err)
	}
	if err = st.(*Storage).Close(); err != nil {
		t.Fatal(err)
	}
	b.failure = uplink.ErrBucketNotEmpty
	if err = s.Delete(b.name); !errors.Is(err, uplink.ErrBucketNotEmpty) || b.name == "" {
		t.Fatal(err)
	}
	b.failure = uplink.ErrPermissionDenied
	it, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = it.Next(); err != nil {
		t.Fatal(err)
	}
	var serviceErr services.ServiceError
	if _, err = it.Next(); !errors.Is(err, services.ErrPermissionDenied) || !errors.Is(err, uplink.ErrPermissionDenied) || !errors.As(err, &serviceErr) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = s.DeleteWithContext(ctx, b.name); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err = s.Get(""); !errors.Is(err, services.ErrRestrictionDissatisfied) {
		t.Fatal(err)
	}
	if _, err = NewServicer(pairs.WithCredential("apikey:invalid")); err == nil || errors.Is(err, types.ErrNotImplemented) {
		t.Fatal(err)
	}
}

func TestGrantValidation(t *testing.T) {
	for _, cred := range []string{"token:invalid", "apikey:invalid"} {
		svc, err := NewServicer(pairs.WithCredential(cred))
		var init services.InitError
		if svc != nil || !errors.As(err, &init) || init.Op != "new_servicer" {
			t.Fatalf("invalid service result %v %v", svc, err)
		}
	}
	s := serviceFixture(t)
	st, err := s.f.NewStorager()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = st.(*Storage).Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResumeBuckets(t *testing.T) {
	s := serviceFixture(t)
	s.buckets = &fakeBuckets{name: "existing"}
	it, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = it.Next(); err != nil || it.ContinuationToken() == "" {
		t.Fatalf("missing bucket cursor: %v", err)
	}
	it, err = s.List(pairs.WithContinuationToken(it.ContinuationToken()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = it.Next(); !errors.Is(err, types.IterateDone) {
		t.Fatal(err)
	}
}
