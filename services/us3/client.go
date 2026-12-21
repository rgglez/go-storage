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
package us3

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"github.com/rgglez/go-storage/v5/services"
)

var (
	bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
	regionName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

type client struct {
	objects                      *s3.Client
	http                         *http.Client
	region, api, public, private string
}

func newClient(f *Factory) (*client, error) {
	keys := strings.Split(f.Credential, ":")
	if len(keys) != 3 || keys[0] != "hmac" || keys[1] == "" || keys[2] == "" || strings.ContainsAny(f.Credential, " \t\n\r") {
		return nil, fmt.Errorf("expected hmac credentials: %w", services.ErrRestrictionDissatisfied)
	}
	endpoint := f.Endpoint
	// Also accept the http:host form used by the other storage adapters.
	if !strings.Contains(endpoint, "://") {
		endpoint = strings.Replace(endpoint, ":", "://", 1)
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("invalid US3 endpoint: %w", services.ErrRestrictionDissatisfied)
	}
	u.Path = ""
	host := strings.ToLower(u.Hostname())
	c := &client{public: keys[1], private: keys[2], region: f.Location}
	if net.ParseIP(host).IsLoopback() || host == "localhost" {
		// Local fixtures must never send bucket operations to UCloud.
		c.api = u.String() + "/"
	} else {
		// UFile and S3 use distinct regional domains. Only the latter accepts SigV4.
		region, ok := strings.CutSuffix(host, ".ufileos.com")
		region = strings.TrimPrefix(region, "s3-")
		if !ok || u.Scheme != "https" || u.Port() != "" || (c.region != "" && c.region != region) {
			return nil, fmt.Errorf("expected a regional US3 HTTPS endpoint: %w", services.ErrRestrictionDissatisfied)
		}
		c.region = region
		u.Host = "s3-" + region + ".ufileos.com"
		c.api = "https://api.ucloud.cn/"
	}
	if !regionName.MatchString(c.region) {
		return nil, fmt.Errorf("invalid US3 location: %w", services.ErrRestrictionDissatisfied)
	}
	c.http = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	c.objects = s3.New(s3.Options{
		BaseEndpoint: aws.String(u.String()), Region: c.region, UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(c.public, c.private, ""),
		HTTPClient:  c.http,
	})
	return c, nil
}

func objectError(err error) error {
	var api smithy.APIError
	if !errors.As(err, &api) {
		return err
	}
	var code error
	switch api.ErrorCode() {
	case "NotFound", "NoSuchKey", "NoSuchUpload", "NoSuchBucket":
		code = services.ErrObjectNotExist
	case "AccessDenied", "Forbidden", "InvalidAccessKeyId", "SignatureDoesNotMatch":
		code = services.ErrPermissionDenied
	case "SlowDown", "Throttling":
		code = services.ErrRequestThrottled
	case "InvalidRange", "InvalidPart", "InvalidPartOrder", "EntityTooSmall", "EntityTooLarge":
		code = services.ErrRestrictionDissatisfied
	default:
		return err
	}
	return fmt.Errorf("%w: %w", code, err)
}
