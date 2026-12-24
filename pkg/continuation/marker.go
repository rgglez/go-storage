// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

// Package continuation handles page markers shared by storage adapters.
package continuation

import (
	"io"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/rgglez/go-storage/v5/types"
)

// Advance requires a new marker whenever a provider reports more pages.
func Advance(current *string, next string) error {
	if next == "" || next == *current {
		return io.ErrNoProgress
	}
	*current = next
	return nil
}

// UploadToken keeps the provider's key and upload ID together. Concurrent
// uploads may share a key, and either component can contain delimiters.
func UploadToken(key, id string) string {
	if key == "" {
		return ""
	}
	return url.QueryEscape(key) + "&" + url.QueryEscape(id)
}

// UploadMarkers decodes a token from UploadToken. An empty token starts a listing.
func UploadMarkers(token string) (string, string, error) {
	if token == "" {
		return "", "", nil
	}
	k, id, ok := strings.Cut(token, "&")
	if !ok || k == "" || strings.Contains(id, "&") {
		return "", "", types.ErrInvalidContinuationToken
	}
	key, err := url.QueryUnescape(k)
	if err != nil {
		return "", "", types.ErrInvalidContinuationToken
	}
	upload, err := url.QueryUnescape(id)
	if err != nil {
		return "", "", types.ErrInvalidContinuationToken
	}
	return key, upload, nil
}

// PartNumber validates the last one-based part number on a non-final page.
// Zero denotes the initial request and is never a checkpoint.
func PartNumber(token string, limit int) (int, error) {
	if token == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(token)
	if err != nil || n < 1 || n >= limit || strconv.Itoa(n) != token {
		return 0, types.ErrInvalidContinuationToken
	}
	return n, nil
}

// TokenFunc reads the current marker from an iterator's request state.
type TokenFunc func() string

func (f TokenFunc) ContinuationToken() string { return f() }

// Offset validates a positive position and leaves room for another page.
func Offset(token string, pageSize int) (int, error) {
	if token == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(token)
	if err != nil || n <= 0 || strconv.Itoa(n) != token || n > math.MaxInt-pageSize {
		return 0, types.ErrInvalidContinuationToken
	}
	return n, nil
}

// AdvanceUpload checks the pair, since a second upload can have the same key.
func AdvanceUpload(key, id *string, nextKey, nextID string) error {
	if nextKey == "" || nextKey == *key && nextID == *id {
		return io.ErrNoProgress
	}
	*key, *id = nextKey, nextID
	return nil
}
