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
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rgglez/go-storage/v5/services"
	"github.com/rgglez/go-storage/v5/types"
)

type client struct {
	endpoint, keyID string
	key             *rsa.PrivateKey
	transport       http.RoundTripper
	mu              sync.RWMutex
	namespace       string
}

// Discover the namespace lazily. A failed lookup can be retried with a new context.
func (c *client) buckets(ctx context.Context) (string, error) {
	c.mu.RLock()
	ns := c.namespace
	c.mu.RUnlock()
	if ns == "" {
		if _, err := c.json(ctx, http.MethodGet, "/n", nil, nil, &ns); err != nil {
			return "", err
		}
		if !validName(ns) {
			return "", errors.New("invalid Object Storage namespace")
		}
		c.mu.Lock()
		c.namespace = ns
		c.mu.Unlock()
	}
	return "/n/" + ns + "/b", nil
}

func (s *Storage) path(ctx context.Context, suffix string) (string, error) {
	base, err := s.client.buckets(ctx)
	if err != nil {
		return "", err
	}
	return base + "/" + s.bucket + suffix, nil
}

// Escape an entire object name as one path parameter, including slashes.
func escape(name string) string {
	return strings.ReplaceAll(url.QueryEscape(name), "+", "%20")
}

// Sign the exact request target that net/http sends. PutObject and UploadPart
// accept streaming bodies without x-content-sha256.
// https://docs.oracle.com/en-us/iaas/Content/API/Concepts/signingrequests.htm
func (c *client) send(ctx context.Context, method, path string, q url.Values, body io.Reader, size int64, headers http.Header) (*http.Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(q) > 0 {
		path += "?" + strings.ReplaceAll(q.Encode(), "+", "%20")
	}
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint+path, body)
	if err != nil {
		return nil, err
	}
	if headers != nil {
		req.Header = headers
	}
	req.ContentLength = size
	req.Header.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	names := []string{"(request-target)", "host", "date"}
	values := []string{strings.ToLower(method) + " " + req.URL.RequestURI(), req.URL.Host, req.Header.Get("Date")}
	if method == http.MethodPut || method == http.MethodPost {
		names = append(names, "content-length")
		values = append(values, strconv.FormatInt(size, 10))
		for _, k := range []string{"content-type", "x-content-sha256", "content-md5"} {
			if v := req.Header.Get(k); v != "" {
				names = append(names, k)
				values = append(values, v)
			}
		}
	}
	for i, k := range names {
		values[i] = k + ": " + values[i]
	}
	digest := sha256.Sum256([]byte(strings.Join(values, "\n")))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.key, crypto.SHA256, digest[:])
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", fmt.Sprintf(`Signature version="1",keyId="%s",algorithm="rsa-sha256",headers="%s",signature="%s"`, c.keyID, strings.Join(names, " "), base64.StdEncoding.EncodeToString(sig)))
	hc := http.Client{Transport: c.transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	defer resp.Body.Close()
	var result struct{ Code string }
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&result)
	var cause error = services.ErrServiceInternal
	switch resp.StatusCode {
	case 401, 403:
		cause = services.ErrPermissionDenied
	case 404:
		// An ambiguous denial must not turn into a successful idempotent delete.
		if result.Code == "NotAuthorizedOrNotFound" {
			cause = services.ErrPermissionDenied
		} else {
			cause = services.ErrObjectNotExist
		}
	case 400, 416:
		cause = services.ErrRestrictionDissatisfied
	case 429:
		cause = services.ErrRequestThrottled
	}
	return nil, fmt.Errorf("OCI %s %d (%s, request %s): %w", method, resp.StatusCode, result.Code, resp.Header.Get("opc-request-id"), cause)
}

func (c *client) json(ctx context.Context, method, path string, q url.Values, in, out any) (header http.Header, err error) {
	var body io.Reader
	var size int64
	h := http.Header{}
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		hash := sha256.Sum256(data)
		h.Set("X-Content-Sha256", base64.StdEncoding.EncodeToString(hash[:]))
		h.Set("Content-Type", "application/json")
		body = bytes.NewReader(data)
		size = int64(len(data))
	}
	resp, err := c.send(ctx, method, path, q, body, size, h)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if out != nil {
		err = json.NewDecoder(resp.Body).Decode(out)
	} else {
		_, err = io.Copy(io.Discard, resp.Body)
	}
	return resp.Header, err
}

// Object listings use an inclusive start key. The other APIs use page tokens.
type pageMarker struct {
	query url.Values
	key   string
}

func newPageMarker(q url.Values, key, token string) pageMarker {
	if token != "" {
		q.Set(key, token)
	}
	return pageMarker{q, key}
}

func (m pageMarker) ContinuationToken() string { return m.query.Get(m.key) }

func (m pageMarker) advance(next string) error {
	if next == "" {
		return types.IterateDone
	}
	if next == m.ContinuationToken() {
		return io.ErrNoProgress
	}
	m.query.Set(m.key, next)
	return nil
}
