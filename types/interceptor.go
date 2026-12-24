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
package types

import (
	"context"
)

// Interceptor observes an operation. It runs before the operation and returns
// a non-nil function that the caller must run once, with the resulting error.
//
// Storage services do not run interceptors. Call them around the operation:
//
//	done := intercept(ctx, "read")
//	n, err := store.ReadWithContext(ctx, path, w)
//	done(err)
type Interceptor func(ctx context.Context, method string) func(error)

// ChainInterceptor combines interceptors into one. They start in the given
// order and finish in reverse order. The result can serve concurrent calls if
// every interceptor can.
func ChainInterceptor(interceptors ...Interceptor) Interceptor {
	return func(ctx context.Context, method string) func(err error) {
		// Each call needs its own callbacks, because calls can overlap.
		fns := make([]func(error), len(interceptors))
		for k, v := range interceptors {
			fns[len(fns)-k-1] = v(ctx, method)
		}
		return func(err error) {
			for _, v := range fns {
				v(err)
			}
		}
	}
}
