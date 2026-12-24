// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package types_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/rgglez/go-storage/v5/types"
)

func TestChainInterceptorIsolation(t *testing.T) {
	var got []string
	trace := func(name string) types.Interceptor {
		return func(_ context.Context, method string) func(error) {
			got = append(got, "start "+name+" "+method)
			return func(err error) { got = append(got, fmt.Sprintf("end %s %s: %v", name, method, err)) }
		}
	}
	chain := types.ChainInterceptor(trace("a"), trace("b"))
	// Overlapping calls must each finish with their own callbacks, in reverse order.
	read := chain(context.Background(), "read")
	write := chain(context.Background(), "write")
	read(errors.New("failed"))
	write(nil)
	want := []string{
		"start a read", "start b read", "start a write", "start b write",
		"end b read: failed", "end a read: failed", "end b write: <nil>", "end a write: <nil>",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	types.ChainInterceptor()(context.Background(), "empty")(nil)
}

func TestChainInterceptorConcurrency(t *testing.T) {
	check := func(_ context.Context, method string) func(error) {
		return func(err error) {
			if err == nil || err.Error() != method {
				t.Errorf("call %s finished with %v", method, err)
			}
		}
	}
	chain := types.ChainInterceptor(check, check)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(method string) {
			defer wg.Done()
			chain(context.Background(), method)(errors.New(method))
		}(fmt.Sprint(i))
	}
	wg.Wait()
}
