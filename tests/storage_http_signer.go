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
package tests

import (
	"bytes"
	"crypto/sha256"
	"io"
	"math/rand"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	. "github.com/smartystreets/goconvey/convey"
	"github.com/stretchr/testify/require"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/pkg/randbytes"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func TestStorageHTTPSignerRead(t *testing.T, store types.Storager) {
	Convey("Given a basic Storager", t, func() {

		Convey("When Read via QuerySignHTTPRead", func() {
			size := rand.Int63n(4 * 1024 * 1024)
			content, err := io.ReadAll(io.LimitReader(randbytes.NewRand(), size))
			if err != nil {
				t.Error(err)
			}

			path := uuid.New().String()
			_, err = store.Write(path, bytes.NewReader(content), size)
			if err != nil {
				t.Error(err)
			}
			defer func() {
				err := store.Delete(path)
				if err != nil {
					t.Error(err)
				}
			}()

			req, err := store.QuerySignHTTPRead(path, time.Duration(time.Hour))

			Convey("The error should be nil", func() {
				So(err, ShouldBeNil)

				So(req, ShouldNotBeNil)
				So(req.URL, ShouldNotBeNil)
			})

			buf := sendSigned(t, req, http.StatusOK)
			Convey("The content should be match", func() {
				So(err, ShouldBeNil)
				So(buf, ShouldNotBeNil)

				So(len(buf), ShouldEqual, size)
				So(sha256.Sum256(buf), ShouldResemble, sha256.Sum256(content))
			})
		})
	})
}

func TestStorageHTTPSignerWrite(t *testing.T, store types.Storager) {
	Convey("Given a basic Storager", t, func() {

		Convey("When Write via QuerySignHTTPWrite", func() {
			size := rand.Int63n(4 * 1024 * 1024)
			content, err := io.ReadAll(io.LimitReader(randbytes.NewRand(), size))
			if err != nil {
				t.Error(err)
			}

			path := uuid.New().String()
			req, err := store.QuerySignHTTPWrite(path, size, time.Duration(time.Hour))

			Convey("The error should be nil", func() {
				So(err, ShouldBeNil)
				So(req, ShouldNotBeNil)
				So(req.URL, ShouldNotBeNil)
			})

			req.Body = io.NopCloser(bytes.NewReader(content))

			sendSigned(t, req, http.StatusOK, http.StatusCreated)
			defer func() {
				err := store.Delete(path)
				if err != nil {
					t.Error(err)
				}
			}()

			Convey("Read should get object data without error", func() {
				var buf bytes.Buffer
				n, err := store.Read(path, &buf)

				Convey("The content should be match", func() {
					So(err, ShouldBeNil)
					So(buf, ShouldNotBeNil)

					So(n, ShouldEqual, size)
					So(sha256.Sum256(buf.Bytes()), ShouldResemble, sha256.Sum256(content))
				})
			})
		})
	})
}

// Do not print transport errors containing a signed URL.
func sendSigned(t *testing.T, req *http.Request, statuses ...int) []byte {
	t.Helper()
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("signed %s request failed", req.Method)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Contains(t, statuses, resp.StatusCode)
	return data
}

func TestStorageHTTPSignerDelete(t *testing.T, store types.Storager) {
	t.Helper()
	key := uuid.NewString()
	_, err := store.Write(key, bytes.NewBufferString("old"), 3)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Delete(key)) })

	// Aborting an upload must leave a published object at the same key intact.
	o, err := store.CreateMultipart(key)
	require.NoError(t, err)
	id := pairs.WithMultipartID(o.MustGetMultipartID())
	t.Cleanup(func() { require.NoError(t, store.Delete(key, id)) })
	req, err := store.QuerySignHTTPDelete(key, time.Minute, id)
	require.NoError(t, err)
	sendSigned(t, req, http.StatusNoContent, http.StatusOK)
	sendSigned(t, req, http.StatusNoContent, http.StatusOK, http.StatusNotFound)
	it, err := store.List(key, pairs.WithListMode(types.ListModePart))
	require.NoError(t, err)
	_, err = it.Next()
	require.ErrorIs(t, err, types.IterateDone)
	var got bytes.Buffer
	_, err = store.Read(key, &got)
	require.NoError(t, err)
	require.Equal(t, "old", got.String())

	req, err = store.QuerySignHTTPDelete(key, time.Minute)
	require.NoError(t, err)
	sendSigned(t, req, http.StatusNoContent, http.StatusOK)
	deleted, err := store.Stat(key)
	require.ErrorIs(t, err, services.ErrObjectNotExist)
	require.Nil(t, deleted)
}
