// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package oss_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/services/oss/v3"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/tests"
)

func TestAppendWithoutCommitWork(t *testing.T) {
	srv := httptest.NewServer(tests.AppendHandler("X-Oss-Next-Append-Position"))
	defer srv.Close()
	s, err := oss.NewStorager(pairs.WithEndpoint(srv.URL), pairs.WithName("test-bucket"), pairs.WithCredential("hmac:test:fake"), pairs.WithWorkDir("/work/"))
	if err != nil {
		t.Fatal(err)
	}
	tests.TestImmediateAppender(t, s)
	tests.TestAppender(t, s)

	o, err := s.CreateAppend("stale")
	if err != nil {
		t.Fatal(err)
	}
	stale := s.Create("stale").SetAppendOffset(0)
	if _, err := s.WriteAppend(o, strings.NewReader("one"), 3); err != nil {
		t.Fatal(err)
	}
	if _, err := s.WriteAppend(stale, strings.NewReader("two"), 3); err == nil {
		t.Fatal("stale append position accepted")
	}
}
