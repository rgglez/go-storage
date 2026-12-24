// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package oss_test

import (
	"bytes"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rgglez/go-storage/services/oss/v3"
	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/services"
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

func TestWriteStat(t *testing.T) {
	srv := httptest.NewServer(tests.AppendHandler("X-Oss-Next-Append-Position"))
	defer srv.Close()
	s, err := oss.NewStorager(pairs.WithEndpoint(srv.URL), pairs.WithName("test-bucket"), pairs.WithCredential("hmac:test:fake"), pairs.WithWorkDir("/work/"))
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("contents")
	for _, size := range []int{len(content), 3, 0} { // Overwrite with shorter data.
		n, err := s.Write("file", bytes.NewReader(content), int64(size), pairs.WithContentType("text/plain"))
		if err != nil || n != int64(size) {
			t.Fatal(n, err)
		}
		o, err := s.Stat("file")
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := o.GetContentLength(); !ok || got != int64(size) {
			t.Fatalf("stat size %d, want %d", got, size)
		}
		var buf bytes.Buffer
		if _, err := s.Read("file", &buf); err != nil || !bytes.Equal(buf.Bytes(), content[:size]) {
			t.Fatalf("read %q, %v", buf.Bytes(), err)
		}
	}
	if err := s.Delete("file"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Stat("file"); !errors.Is(err, services.ErrObjectNotExist) {
		t.Fatalf("stat after delete: %v", err)
	}
}
