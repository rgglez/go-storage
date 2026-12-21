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
package cephfs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// Service exists for the generated API. CephFS has no bucket operations.
type Service struct {
	features types.ServiceFeatures
	types.UnimplementedServicer
}

func (s *Service) String() string { return "Servicer cephfs" }

func NewServicer(opts ...types.Pair) (types.Servicer, error) {
	var f Factory
	if err := f.WithPairs(opts...); err != nil {
		return nil, err
	}
	return f.NewServicer()
}

// Storage holds an open directory on a kernel-mounted Ceph filesystem.
type Storage struct {
	root         *os.Root
	workDir      string
	defaultPairs types.DefaultStoragePairs
	features     types.StorageFeatures
	types.UnimplementedStorager
}

func (s *Storage) String() string { return "Storager cephfs " + s.workDir }

// Close releases the directory handle. It leaves the filesystem mounted.
func (s *Storage) Close() error { return s.root.Close() }

// NewStorager opens an existing directory using the mount's CephX identity.
func NewStorager(opts ...types.Pair) (types.Storager, error) {
	var f Factory
	if err := f.WithPairs(opts...); err != nil {
		return nil, err
	}
	return f.NewStorager()
}

func (f *Factory) newStorage() (types.Storager, error) {
	fail := func(err error) (types.Storager, error) {
		return nil, services.InitError{Op: "new_storager", Type: Type, Err: err}
	}
	if f.Endpoint != "" || f.Credential != "" {
		return fail(fmt.Errorf("%w: configure endpoint and credentials on the CephFS mount", services.ErrRestrictionDissatisfied))
	}
	dir := filepath.Clean(f.WorkDir)
	if !filepath.IsAbs(dir) || (f.WorkDir != dir && f.WorkDir != dir+"/") {
		return fail(fmt.Errorf("%w: work_dir must be a clean absolute directory", services.ErrRestrictionDissatisfied))
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fail(err)
	}
	if err := checkMount(root); err != nil {
		root.Close()
		return fail(err)
	}
	return f.storageAt(root), nil
}

func (f *Factory) storageAt(root *os.Root) *Storage {
	return &Storage{
		root:         root,
		workDir:      strings.TrimSuffix(root.Name(), "/") + "/",
		defaultPairs: f.storageDefaults(),
		features:     f.storageFeatures(),
	}
}

// Keep absolute paths from Metadata usable, but pass only relative names to os.Root.
func (s *Storage) relative(path string) (string, error) {
	if filepath.IsAbs(path) {
		if path == strings.TrimSuffix(s.workDir, "/") {
			return ".", nil
		}
		if !strings.HasPrefix(path, s.workDir) {
			return "", services.ErrRestrictionDissatisfied
		}
		path = strings.TrimPrefix(path, s.workDir)
	}
	if path == "" {
		return ".", nil
	}
	name := strings.TrimSuffix(path, "/")
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\x00\\") {
		return "", services.ErrRestrictionDissatisfied
	}
	return name, nil
}

func (s *Storage) entry(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	name, err := s.relative(path)
	if err != nil {
		return "", err
	}
	if name == "." {
		return "", services.ErrObjectModeInvalid
	}
	return name, nil
}

func (s *Storage) formatError(op string, err error, paths ...string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		err = fmt.Errorf("%w: %w", services.ErrObjectNotExist, err)
	case errors.Is(err, fs.ErrPermission):
		err = fmt.Errorf("%w: %w", services.ErrPermissionDenied, err)
	}
	return services.StorageError{Op: op, Err: err, Storager: s, Path: paths}
}
