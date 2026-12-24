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
package minio

import (
	"context"
	"net/http"
	"strconv"

	"github.com/minio/minio-go/v7"
	"github.com/rgglez/go-storage/v5/pkg/continuation"
)

type storagePageStatus struct {
	buckets []minio.BucketInfo
}

func (i *storagePageStatus) ContinuationToken() string {
	return ""
}

// Core.ListObjectsV2 uses context.Background in minio-go v7.0.70.
// Bind the caller's context only to this listing, sharing the connection pool.
type listingTransport struct {
	ctx  context.Context
	base http.RoundTripper
}

func (t listingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return t.base.RoundTrip(req.WithContext(t.ctx))
}

type objectPageStatus struct {
	core                     minio.Core
	prefix, delimiter, token string
}

func (i *objectPageStatus) ContinuationToken() string { return i.token }

type uploadPageStatus struct {
	prefix, keyMarker, uploadIDMarker string
}

func (i *uploadPageStatus) ContinuationToken() string {
	return continuation.UploadToken(i.keyMarker, i.uploadIDMarker)
}

type partPageStatus struct {
	key, uploadID string
	marker        int
}

func (i *partPageStatus) ContinuationToken() string { return strconv.Itoa(i.marker) }
