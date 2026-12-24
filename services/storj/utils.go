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
	"fmt"
	"strings"
	"sync"

	"storj.io/uplink"

	"github.com/rgglez/go-storage/credential"
	ps "github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// Service owns the Uplink project shared by its bucket handles.
type Service struct {
	project      *uplink.Project
	buckets      bucketClient
	closeProject func() error
	f            Factory

	defaultPairs types.DefaultServicePairs
	features     types.ServiceFeatures

	types.UnimplementedServicer
}

// String implements Servicer.String
func (s *Service) String() string {
	return fmt.Sprintf("Servicer storj")
}

// NewServicer creates a service client.
func NewServicer(pairs ...types.Pair) (types.Servicer, error) {
	f := Factory{}
	err := f.WithPairs(pairs...)
	if err != nil {
		return nil, err
	}
	return f.NewServicer()
}

func (f *Factory) openProject(op string) (project *uplink.Project, err error) {
	defer func() {
		if err != nil {
			err = services.InitError{Op: op, Type: Type, Err: err}
		}
	}()
	cp, err := credential.Parse(f.Credential)
	if err != nil {
		return nil, err
	}
	if cp.Protocol() != credential.ProtocolAPIKey {
		return nil, services.PairUnsupportedError{Pair: ps.WithCredential("")}
	}
	access, err := uplink.ParseAccess(cp.APIKey())
	if err != nil {
		return nil, err
	}
	return uplink.OpenProject(context.Background(), access)
}

func (f *Factory) newService() (types.Servicer, error) {
	project, err := f.openProject("new_servicer")
	if err != nil {
		return nil, err
	}
	return &Service{
		project:      project,
		buckets:      projectBuckets{project},
		closeProject: sync.OnceValue(project.Close),
		defaultPairs: f.serviceDefaults(),
		f:            *f,
		features:     f.serviceFeatures(),
	}, nil
}

// Close releases the project after the last bucket operation.
func (s *Service) Close() error { return s.closeProject() }

type Storage struct {
	f Factory

	project      *uplink.Project
	closeProject func() error
	defaultPairs types.DefaultStoragePairs
	features     types.StorageFeatures

	name    string
	workDir string
	types.UnimplementedStorager
}

// String implements Storager.String
func (s *Storage) String() string {
	return fmt.Sprintf(
		"Storager storj {Name: %s, WorkDir: %s}",
		s.name, s.workDir,
	)
}

// NewStorager will create Storager only.
func NewStorager(pairs ...types.Pair) (types.Storager, error) {
	f := Factory{}
	err := f.WithPairs(pairs...)
	if err != nil {
		return nil, err
	}
	return f.newStorage()
}

// NewStorage will create Storager only.
func (f *Factory) newStorage() (types.Storager, error) {
	project, err := f.openProject("new_storager")
	if err != nil {
		return nil, err
	}
	st := f.storageFor(project, f.Name)
	st.closeProject = sync.OnceValue(project.Close)
	return st, nil
}

func (f Factory) storageFor(project *uplink.Project, name string) *Storage {
	f.Name = name
	workDir := f.WorkDir
	if workDir == "" {
		workDir = "/"
	}
	return &Storage{project: project, defaultPairs: f.storageDefaults(), f: f, features: f.storageFeatures(), name: name, workDir: workDir}
}

// Close releases a standalone storage project. Service handles borrow theirs.
func (s *Storage) Close() error {
	if s.closeProject != nil {
		return s.closeProject()
	}
	return nil
}

func (s *Service) formatError(op string, err error, name string) error {
	if err == nil {
		return nil
	}
	return services.ServiceError{Op: op, Servicer: s, Name: name, Err: formatError(err)}
}

func (s *Storage) formatError(op string, err error, path ...string) error {
	if err == nil {
		return nil
	}

	return services.StorageError{
		Op:       op,
		Err:      formatError(err),
		Storager: s,
		Path:     path,
	}
}

func formatError(err error) error {
	switch {
	case errors.Is(err, uplink.ErrBucketNotFound), errors.Is(err, uplink.ErrObjectNotFound):
		return fmt.Errorf("%w: %w", services.ErrObjectNotExist, err)
	case errors.Is(err, uplink.ErrPermissionDenied):
		return fmt.Errorf("%w: %w", services.ErrPermissionDenied, err)
	}

	return err
}

func (s *Storage) getAbsPath(path string) string {
	if strings.HasPrefix(path, "/") {
		return path
	}

	return s.workDir + path
}
