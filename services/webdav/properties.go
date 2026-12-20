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
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

const propfindBody = `<propfind xmlns="DAV:"><prop><resourcetype/><getcontentlength/><getcontenttype/><getlastmodified/><getetag/></prop></propfind>`

type resourceType struct {
	Collection *struct{} `xml:"DAV: collection"`
}

type properties struct {
	Type        *resourceType `xml:"DAV: resourcetype"`
	Length      *int64        `xml:"DAV: getcontentlength"`
	ContentType string        `xml:"DAV: getcontenttype"`
	Modified    string        `xml:"DAV: getlastmodified"`
	ETag        string        `xml:"DAV: getetag"`
}

type multistatus struct {
	XMLName   xml.Name `xml:"DAV: multistatus"`
	Responses []struct {
		Href   string `xml:"DAV: href"`
		Status string `xml:"DAV: status"`
		Props  []struct {
			Status string     `xml:"DAV: status"`
			Values properties `xml:"DAV: prop"`
		} `xml:"DAV: propstat"`
	} `xml:"DAV: response"`
}

func checkStatus(status string) error {
	fields := strings.Fields(status)
	if len(fields) < 2 {
		return services.ErrUnexpected
	}
	code, err := strconv.Atoi(fields[1])
	if err != nil {
		return services.ErrUnexpected
	}
	if code != http.StatusOK {
		return statusError(code)
	}
	return nil
}

// PROPFIND can return a separate status for each group of properties.
// Missing optional metadata must not hide the success of resourcetype.
func (s *Storage) find(ctx context.Context, name string, children bool) (*types.Object, []*types.Object, error) {
	target, depth := name, "0"
	if children {
		depth = "1"
		if name != "" {
			target += "/"
		}
	}
	req, err := s.request(ctx, "PROPFIND", target, strings.NewReader(propfindBody))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Depth", depth)
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMultiStatus {
		return nil, nil, statusError(resp.StatusCode)
	}
	var result multistatus
	if err := xml.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, nil, fmt.Errorf("WebDAV PROPFIND: %w", err)
	}
	var self *types.Object
	var entries []*types.Object
	base := strings.TrimSuffix(req.URL.Path, "/")
	for _, item := range result.Responses {
		href, err := url.Parse(item.Href)
		if err != nil || !strings.HasPrefix(href.Path, "/") || href.User != nil || href.RawQuery != "" || href.Fragment != "" {
			return nil, nil, services.ErrUnexpected
		}
		if href.Host != "" && (!strings.EqualFold(href.Host, req.URL.Host) || href.Scheme != req.URL.Scheme) {
			return nil, nil, services.ErrUnexpected
		}
		path := strings.TrimSuffix(href.Path, "/")
		child := name
		if path != base {
			part, ok := strings.CutPrefix(path, base+"/")
			if !children || !ok || part == "" || !validPath(part) || strings.Contains(part, "/") {
				return nil, nil, fmt.Errorf("unexpected PROPFIND path: %w", services.ErrUnexpected)
			}
			child = target + part
		}
		if item.Status != "" {
			if err := checkStatus(item.Status); err != nil {
				if path != base && errors.Is(err, services.ErrObjectNotExist) {
					return nil, nil, fmt.Errorf("missing PROPFIND child: %w", services.ErrUnexpected)
				}
				return nil, nil, err
			}
		}
		o := types.NewObject(s, true)
		o.Path, o.ID = child, s.workDir+child
		var failure error
		for _, group := range item.Props {
			if err := checkStatus(group.Status); err != nil {
				failure = err
				continue
			}
			p := group.Values
			if p.Type != nil {
				o.Mode = types.ModeRead
				if p.Type.Collection != nil {
					o.Mode = types.ModeDir
				}
			}
			if p.Length != nil {
				o.SetContentLength(*p.Length)
			}
			if p.ContentType != "" {
				o.SetContentType(p.ContentType)
			}
			if p.ETag != "" {
				o.SetEtag(p.ETag)
			}
			if t, err := http.ParseTime(p.Modified); err == nil {
				o.SetLastModified(t)
			}
		}
		if o.Mode == 0 {
			// A 404 for a property says nothing about the resource itself.
			if failure == nil || errors.Is(failure, services.ErrObjectNotExist) {
				failure = fmt.Errorf("missing DAV:resourcetype: %w", services.ErrUnexpected)
			}
			return nil, nil, failure
		}
		if path == base {
			self = o
		} else {
			entries = append(entries, o)
		}
	}
	if self == nil {
		return nil, nil, fmt.Errorf("missing PROPFIND target: %w", services.ErrUnexpected)
	}
	return self, entries, nil
}
