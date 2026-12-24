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
	"strings"
	"testing"

	"github.com/google/uuid"
	. "github.com/smartystreets/goconvey/convey"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/pkg/randbytes"
	"github.com/rgglez/go-storage/v5/types"
)

func TestAppender(t *testing.T, store types.Storager) {
	Convey("Given a basic Storager", t, func() {

		Convey("When CreateAppend", func() {
			path := uuid.NewString()
			o, err := store.CreateAppend(path)

			defer func() {
				err := store.Delete(path)
				if err != nil {
					t.Error(err)
				}
			}()

			Convey("The error should be nil", func() {
				So(err, ShouldBeNil)
			})

			Convey("The Object Mode should be appendable", func() {
				// Append object's mode must be appendable.
				So(o.Mode.IsAppend(), ShouldBeTrue)
			})
		})

		Convey("When CreateAppend with an existing object", func() {
			path := uuid.NewString()
			o, err := store.CreateAppend(path)

			defer func() {
				err := store.Delete(path)
				if err != nil {
					t.Error(err)
				}
			}()

			Convey("The first returned error should be nil", func() {
				So(err, ShouldBeNil)
			})

			size := rand.Int63n(4 * 1024 * 1024) // Max file size is 4MB
			r := io.LimitReader(randbytes.NewRand(), size)

			_, err = store.WriteAppend(o, r, size)
			if err != nil {
				t.Fatal(err)
			}

			err = store.CommitAppend(o)
			if err != nil {
				t.Fatal(err)
			}

			o, err = store.CreateAppend(path)

			Convey("The second returned error also should be nil", func() {
				So(err, ShouldBeNil)
			})

			Convey("The Object Mode should be appendable", func() {
				// Append object's mode must be appendable.
				So(o.Mode.IsAppend(), ShouldBeTrue)
			})

			Convey("The object append offset should be 0", func() {
				So(o.MustGetAppendOffset(), ShouldBeZeroValue)
			})
		})

		Convey("When Delete", func() {
			path := uuid.NewString()
			_, err := store.CreateAppend(path)
			if err != nil {
				t.Error(err)
			}

			err = store.Delete(path)
			Convey("The first returned error should be nil", func() {
				So(err, ShouldBeNil)
			})

			err = store.Delete(path)
			Convey("The second returned error also should be nil", func() {
				So(err, ShouldBeNil)
			})
		})

		Convey("When WriteAppend", func() {
			path := uuid.NewString()
			o, err := store.CreateAppend(path)
			if err != nil {
				t.Error(err)
			}

			defer func() {
				err := store.Delete(path)
				if err != nil {
					t.Error(err)
				}
			}()

			size := rand.Int63n(4 * 1024 * 1024) // Max file size is 4MB
			content, _ := io.ReadAll(io.LimitReader(randbytes.NewRand(), size))
			r := bytes.NewReader(content)

			n, err := store.WriteAppend(o, r, size)

			Convey("WriteAppend error should be nil", func() {
				So(err, ShouldBeNil)
			})
			Convey("WriteAppend size should be equal to n", func() {
				So(n, ShouldEqual, size)
			})
		})

		Convey("When CommitAppend", func() {
			path := uuid.NewString()
			o, err := store.CreateAppend(path)
			if err != nil {
				t.Error(err)
			}

			defer func() {
				err := store.Delete(path)
				if err != nil {
					t.Error(err)
				}
			}()

			size := rand.Int63n(4 * 1024 * 1024) // Max file size is 4MB
			content, _ := io.ReadAll(io.LimitReader(randbytes.NewRand(), size))

			_, err = store.WriteAppend(o, bytes.NewReader(content), size)
			if err != nil {
				t.Error(err)
			}

			_, err = store.WriteAppend(o, bytes.NewReader(content), size)
			if err != nil {
				t.Error(err)
			}

			err = store.CommitAppend(o)

			Convey("CommitAppend error should be nil", func() {
				So(err, ShouldBeNil)
			})

			var buf bytes.Buffer
			_, err = store.Read(path, &buf, pairs.WithSize(size*2))

			Convey("Read error should be nil", func() {
				So(err, ShouldBeNil)
			})
			Convey("The content should be match", func() {
				So(sha256.Sum256(buf.Bytes()), ShouldResemble, sha256.Sum256(bytes.Repeat(content, 2)))
			})
		})
	})
}

// TestImmediateAppender checks services whose CommitAppend has no work to do.
// Such a no-op is valid only if CreateAppend stores an empty object and every
// successful WriteAppend is readable, with its offset updated, before the commit.
func TestImmediateAppender(t *testing.T, store types.Storager) {
	check := func(t *testing.T, o *types.Object, stage, want string) {
		t.Helper()
		var buf bytes.Buffer
		if _, err := store.Read(o.Path, &buf); err != nil {
			t.Fatalf("%s: read: %v", stage, err)
		}
		if buf.String() != want {
			t.Fatalf("%s: read %q, want %q", stage, buf.String(), want)
		}
		if offset, ok := o.GetAppendOffset(); !ok || offset != int64(len(want)) {
			t.Fatalf("%s: append offset %d (set: %t), want %d", stage, offset, ok, len(want))
		}
	}
	create := func(t *testing.T) *types.Object {
		t.Helper()
		path := uuid.NewString()
		o, err := store.CreateAppend(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := store.Delete(path); err != nil {
				t.Error(err)
			}
		})
		return o
	}

	t.Run("without writes", func(t *testing.T) {
		o := create(t)
		check(t, o, "before commit", "")
		if err := store.CommitAppend(o); err != nil {
			t.Fatal(err)
		}
		check(t, o, "after commit", "")
	})

	t.Run("with writes", func(t *testing.T) {
		o := create(t)
		want := ""
		for _, chunk := range []string{"first,", "second"} {
			n, err := store.WriteAppend(o, strings.NewReader(chunk), int64(len(chunk)))
			if err != nil || n != int64(len(chunk)) {
				t.Fatalf("append %q: %d, %v", chunk, n, err)
			}
			want += chunk
			check(t, o, "before commit", want)
		}
		if err := store.CommitAppend(o); err != nil {
			t.Fatal(err)
		}
		check(t, o, "after commit", want)
	})
}
