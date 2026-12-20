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
package webdav

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"

	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

// Service exists for the generated API. WebDAV has no bucket operations.
type Service struct {
	features types.ServiceFeatures
	types.UnimplementedServicer
}

func (s *Service) String() string { return "Servicer webdav" }

func NewServicer(opts ...types.Pair) (types.Servicer, error) {
	var f Factory
	if err := f.WithPairs(opts...); err != nil {
		return nil, err
	}
	return f.NewServicer()
}

// Storage addresses a working directory under one WebDAV endpoint.
type Storage struct {
	base                    url.URL
	user, password, workDir string
	defaultPairs            types.DefaultStoragePairs
	features                types.StorageFeatures
	types.UnimplementedStorager
}

func (s *Storage) String() string {
	return fmt.Sprintf("Storager webdav {Endpoint: %s, WorkDir: %s}", s.base.String(), s.workDir)
}

// NewStorager validates the configuration. Authentication happens on the first request.
func NewStorager(opts ...types.Pair) (types.Storager, error) {
	var f Factory
	if err := f.WithPairs(opts...); err != nil {
		return nil, err
	}
	return f.NewStorager()
}

func (f *Factory) newStorage() (types.Storager, error) {
	invalid := func(field string) error {
		return services.InitError{Op: "new_storager", Type: Type, Err: fmt.Errorf("invalid %s: %w", field, services.ErrRestrictionDissatisfied)}
	}
	u, err := url.Parse(f.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !validPath(strings.Trim(u.Path, "/")) {
		return nil, invalid("endpoint")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	cred, ok := strings.CutPrefix(f.Credential, "basic:")
	user, password, sep := strings.Cut(cred, ":")
	if !ok || !sep || user == "" || password == "" {
		return nil, invalid("credential")
	}
	work := strings.Trim(f.WorkDir, "/")
	if !validPath(work) {
		return nil, invalid("work_dir")
	}
	if work != "" {
		work += "/"
	}
	return &Storage{base: *u, user: user, password: password, workDir: "/" + work, features: f.storageFeatures(), defaultPairs: f.storageDefaults()}, nil
}

func validPath(name string) bool {
	return name == "" || (name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, "\\\x00"))
}

// Absolute paths must include the configured working directory.
func (s *Storage) relative(name string) (string, error) {
	if strings.HasPrefix(name, "/") {
		if name == strings.TrimSuffix(s.workDir, "/") {
			return "", nil
		}
		var ok bool
		name, ok = strings.CutPrefix(name, s.workDir)
		if !ok {
			return "", services.ErrRestrictionDissatisfied
		}
	}
	name = strings.TrimSuffix(name, "/")
	if !validPath(name) {
		return "", services.ErrRestrictionDissatisfied
	}
	return name, nil
}

func (s *Storage) address(name string) string {
	u := s.base
	u.Path += s.workDir + name
	return u.String()
}

func (s *Storage) formatError(op string, err error, path ...string) error {
	if err == nil {
		return nil
	}
	return services.StorageError{Op: op, Err: err, Storager: s, Path: path}
}

// A redirected DAV method may change its target or become a GET.
var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (s *Storage) request(ctx context.Context, method, name string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, s.address(name), body)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(s.user, s.password)
	req.Header.Set("Accept-Encoding", "identity")
	return req, nil
}

func statusError(code int) error {
	cause := services.ErrUnexpected
	switch code {
	case 401, 403:
		cause = services.ErrPermissionDenied
	case 404, 410:
		cause = services.ErrObjectNotExist
	case 409, 412, 423:
		cause = services.ErrRestrictionDissatisfied
	case 429:
		cause = services.ErrRequestThrottled
	case 500, 502, 503, 504, 507:
		cause = services.ErrServiceInternal
	}
	return fmt.Errorf("WebDAV HTTP %d: %w", code, cause)
}

// A 207 response can contain failures. Only PROPFIND accepts it as a result.
func send(req *http.Request, accepted ...int) error {
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	for _, code := range accepted {
		if resp.StatusCode == code {
			return nil
		}
	}
	return statusError(resp.StatusCode)
}
