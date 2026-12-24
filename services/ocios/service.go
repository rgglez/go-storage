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
package ocios

import (
	"context"
	"net/http"
	"net/url"

	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

func (s *Service) create(ctx context.Context, name string, opt pairServiceCreate) (types.Storager, error) {
	if !validName(name) || s.f.Compartment == "" {
		return nil, services.ErrRestrictionDissatisfied
	}
	base, err := s.client.buckets(ctx)
	if err != nil {
		return nil, err
	}
	data := map[string]string{"compartmentId": s.f.Compartment, "name": name}
	if _, err = s.client.json(ctx, http.MethodPost, base, nil, data, nil); err != nil {
		return nil, err
	}
	return s.f.storageFor(s.client, name), nil
}

func (s *Service) get(ctx context.Context, name string, opt pairServiceGet) (types.Storager, error) {
	if !validName(name) {
		return nil, services.ErrRestrictionDissatisfied
	}
	base, err := s.client.buckets(ctx)
	if err != nil {
		return nil, err
	}
	if _, err = s.client.json(ctx, http.MethodHead, base+"/"+name, nil, nil, nil); err != nil {
		return nil, err
	}
	return s.f.storageFor(s.client, name), nil
}

func (s *Service) delete(ctx context.Context, name string, opt pairServiceDelete) error {
	if !validName(name) {
		return services.ErrRestrictionDissatisfied
	}
	base, err := s.client.buckets(ctx)
	if err != nil {
		return err
	}
	_, err = s.client.json(ctx, http.MethodDelete, base+"/"+name, nil, nil, nil)
	return ignoreMissing(err)
}

func (s *Service) list(ctx context.Context, opt pairServiceList) (*types.StoragerIterator, error) {
	if s.f.Compartment == "" {
		return nil, services.ErrRestrictionDissatisfied
	}
	base, err := s.client.buckets(ctx)
	if err != nil {
		return nil, err
	}
	q := url.Values{"compartmentId": {s.f.Compartment}}
	marker := newPageMarker(q, "page", opt.ContinuationToken)
	return types.NewStoragerIterator(ctx, func(ctx context.Context, page *types.StoragerPage) error {
		var items []struct{ Name string }
		h, err := s.client.json(ctx, http.MethodGet, base, q, nil, &items)
		if err != nil {
			return s.formatError("list", err, "")
		}
		for _, item := range items {
			if !validName(item.Name) {
				return services.ErrUnexpected
			}
			page.Data = append(page.Data, s.f.storageFor(s.client, item.Name))
		}
		return marker.advance(h.Get("opc-next-page"))
	}, marker), nil
}
