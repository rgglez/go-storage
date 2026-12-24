// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package qingstor

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/tests"
)

func TestAppendWithoutCommitWork(t *testing.T) {
	srv := httptest.NewServer(tests.AppendHandler("X-QS-Next-Append-Position"))
	defer srv.Close()
	s, err := NewStorager(pairs.WithEndpoint("http:qingstor.test"), pairs.WithName("test-bucket"), pairs.WithCredential("hmac:test:fake"), pairs.WithWorkDir("/work/"), pairs.WithLocation("pek3a"))
	if err != nil {
		t.Fatal(err)
	}
	// The SDK prefixes the host with the zone, so send every request to the receiver.
	s.(*Storage).config.Connection = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, srv.Listener.Addr().String())
		},
	}}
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
