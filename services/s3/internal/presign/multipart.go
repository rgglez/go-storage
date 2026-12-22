// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

// Package presign adds multipart presigning for operations missing from the S3 SDK.
package presign

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go/middleware"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"github.com/rgglez/go-storage/v5/services"
)

// ValidExpiry allows the SDK default or a lifetime of one second to seven days.
func ValidExpiry(ttl time.Duration) bool {
	return ttl == 0 || (ttl >= time.Second && ttl <= 7*24*time.Hour)
}

// Request runs the SDK serializer and endpoint resolver without sending the
// request. Use the same signing step for DeleteObject and AbortMultipartUpload
// so both preserve the expected owner as a header.
func Request[I, O any](ctx context.Context, expire time.Duration, op func(context.Context, *I, ...func(*s3.Options)) (*O, error), input *I) (*http.Request, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if expire == 0 {
		expire = 15 * time.Minute // Same default as s3.PresignClient.
	}
	if !ValidExpiry(expire) {
		return nil, services.ErrRestrictionDissatisfied
	}
	var signed *http.Request
	_, err := op(ctx, input, func(opts *s3.Options) {
		opts.HTTPClient = smithyhttp.NopClient{}
		opts.APIOptions = append(opts.APIOptions, func(stack *middleware.Stack) error {
			sign := middleware.FinalizeMiddlewareFunc("Signing", func(call context.Context, in middleware.FinalizeInput, _ middleware.FinalizeHandler) (middleware.FinalizeOutput, middleware.Metadata, error) {
				req := in.Request.(*smithyhttp.Request).Build(ctx)
				var err error
				signed, err = signMultipartRequest(call, opts, req, expire)
				return middleware.FinalizeOutput{Result: new(O)}, middleware.Metadata{}, err
			})
			_, err := stack.Finalize.Swap("Signing", sign)
			return err
		})
	})
	if err != nil {
		return nil, err
	}
	if signed == nil {
		return nil, services.ErrCapabilityInsufficient
	}
	return signed, nil
}

func signMultipartRequest(ctx context.Context, opts *s3.Options, r *http.Request, expire time.Duration) (*http.Request, error) {
	// Only carry operation headers. Retry IDs and SDK telemetry are local.
	for name := range r.Header {
		if !strings.HasPrefix(strings.ToLower(name), "x-amz-") && name != "Content-Type" {
			r.Header.Del(name)
		}
	}
	r.Header.Del("X-Amz-Content-Sha256")
	var body []byte
	if r.Body != nil {
		defer r.Body.Close()
		var err error
		body, err = io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
	}
	q := r.URL.Query()
	q.Set("X-Amz-Expires", strconv.FormatInt(int64(expire/time.Second), 10))
	r.URL.RawQuery = q.Encode()
	credentials, err := opts.Credentials.Retrieve(ctx)
	if err != nil {
		return nil, err
	}
	signer := NewSigner()
	url, headers, err := signer.PresignHTTP(ctx, credentials, r, "UNSIGNED-PAYLOAD", "s3", opts.Region, time.Now())
	if err != nil {
		return nil, err
	}
	signed, err := http.NewRequestWithContext(r.Context(), r.Method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	signed.Header = headers
	return signed, nil
}

// NewSigner keeps operation headers in the request, including the bucket owner
// and any customer-provided encryption key. The SDK has escaped the path.
func NewSigner() *v4.Signer {
	return v4.NewSigner(func(o *v4.SignerOptions) {
		o.DisableURIPathEscaping = true
		o.DisableHeaderHoisting = true
	})
}
