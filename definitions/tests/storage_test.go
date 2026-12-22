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
package main

import (
	"context"
	"io"
	"slices"
	"testing"

	"github.com/rgglez/go-storage/v5/types"
)

type Storage struct {
	defaultPairs types.DefaultStoragePairs
	features     types.StorageFeatures

	Pairs  []types.Pair
	blocks []string

	types.UnimplementedStorager
}

func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
	s.Pairs = opt.pairs
	return opt.Size, nil
}

// The generated wrapper must delegate the slice without passing it as a path to formatError.
func (s *Storage) combineBlock(ctx context.Context, o *types.Object, bids []string, opt pairStorageCombineBlock) error {
	s.blocks = bids
	return nil
}

func TestCombineBlockArguments(t *testing.T) {
	var s Storage
	want := []string{"b", "a", "b"}
	if err := s.CombineBlock(nil, want); err != nil || !slices.Equal(s.blocks, want) {
		t.Fatalf("CombineBlock received %v, error %v", s.blocks, err)
	}
}
