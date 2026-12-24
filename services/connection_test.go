package services

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

func TestConnectionScheme(t *testing.T) {
	for _, conn := range []string{"", "1bad://", "bad type://", "bad#type://", "bad@type://", "bad\n://", "bad:/?endpoint=https://test", "bad:private://"} {
		got, err := NewFactoryFromString(conn, pairs.WithCredential("private"))
		if got != nil || !errors.Is(err, ErrConnectionStringInvalid) || strings.Contains(err.Error(), "private") {
			t.Errorf("expected redacted invalid connection error for %q", conn)
		}
	}
	if _, err := NewFactoryFromString("unregistered-test://bucket"); !errors.Is(err, ErrServiceNotRegistered) {
		t.Fatal(err)
	}
}

func TestConnectionSchema(t *testing.T) {
	schema := map[string]string{"name": "string", "work_dir": "string", "credential": "string", "endpoint": "string"}
	for _, tt := range []struct {
		label, body string
		keys        []string
		want        []types.Pair
	}{
		{"credential only", "token:test/docs/", []string{"credential"}, []types.Pair{pairs.WithCredential("token:test"), pairs.WithWorkDir("/docs/")}},
		{"credential with bucket", "hmac:test:fake/bucket/data", []string{"credential", "name"}, []types.Pair{pairs.WithCredential("hmac:test:fake"), pairs.WithName("bucket"), pairs.WithWorkDir("/data")}},
		{"named", "bucket/data?credential=file:/tmp/key", []string{"credential", "name"}, []types.Pair{pairs.WithName("bucket"), pairs.WithWorkDir("/data"), pairs.WithCredential("file:/tmp/key")}},
		{"endpoint only", "host/path", []string{"endpoint"}, []types.Pair{pairs.WithEndpoint("host"), pairs.WithWorkDir("/path")}},
		{"FTP", "basic:user:pass@tcp:host:21/pub/", []string{"credential", "endpoint"}, []types.Pair{pairs.WithCredential("basic:user:pass"), pairs.WithEndpoint("tcp:host:21"), pairs.WithWorkDir("/pub/")}},
		{"path only", "/tmp/dir", nil, []types.Pair{pairs.WithWorkDir("/tmp/dir")}},
	} {
		t.Run(tt.label, func(t *testing.T) {
			opts := map[string]string{"work_dir": "string"}
			for _, k := range tt.keys {
				opts[k] = schema[k]
			}
			got, err := ParseFactoryString(tt.body, opts, nil)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("unexpected path or options: %v", err)
			}
		})
	}
	if _, err := ParseFactoryString("relative/path", map[string]string{"work_dir": "string"}, nil); !errors.Is(err, ErrConnectionStringInvalid) {
		t.Error("relative path accepted")
	}
	called := false
	_, err := ParseFactoryString("/archive.tar/data?bad=1", schema, func(string) { called = true })
	if called || !errors.Is(err, ErrConnectionStringInvalid) {
		t.Error("invalid options must not apply custom paths")
	}
}

func TestLegacyConnectionSchema(t *testing.T) {
	const key = "legacy-test"
	RegisterSchema(key, map[string]string{"flag": "bool", "size": "uint64", "offset": "int64", "delay": "time.Duration", "data": "[]byte", "label": "string"})
	defer delete(servicePairMaps, key)
	ty, got, err := parseConnectionString(key + "://bucket/prefix?flag&flag=false&size=1&offset=-2&delay=30s&delay=5&data=+w==&data=+w&label=a%26b")
	want := []types.Pair{pairs.WithName("bucket"), pairs.WithWorkDir("/prefix"),
		{Key: "flag", Value: true}, {Key: "flag", Value: false}, {Key: "size", Value: uint64(1)}, {Key: "offset", Value: int64(-2)},
		{Key: "delay", Value: 30 * time.Second}, {Key: "delay", Value: time.Duration(5)}, {Key: "data", Value: []byte{251}}, {Key: "data", Value: []byte{251}}, {Key: "label", Value: "a&b"}}
	if err != nil || ty != key || !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected legacy options: %v, %v", got, err)
	}
	for _, q := range []string{"flag=private", "size=-1", "delay=private", "data=private===", "unknown=private"} {
		store, err := NewStoragerFromString(key+"://?"+q, pairs.WithCredential("private"))
		if store != nil || !errors.Is(err, ErrConnectionStringInvalid) || strings.Contains(err.Error(), "private") {
			t.Error("expected redacted parse error")
		}
	}
}

func FuzzConnectionString(f *testing.F) {
	for _, seed := range []string{"memory:", "s3://bucket?endpoint=https://example.com", "s3://hmac:a:b@https://host/name/", "fs:///tmp", "s3://?credential=%"} {
		f.Add(seed)
	}
	schema := map[string]string{"name": "string", "credential": "string", "endpoint": "string", "work_dir": "string", "flag": "bool"}
	f.Fuzz(func(t *testing.T, input string) {
		_, body, err := parseConn(input)
		if err == nil {
			_, err = ParseFactoryString(body, schema, nil)
		}
		if err != nil && !errors.Is(err, ErrConnectionStringInvalid) {
			t.Error("unexpected parse error")
		}
	})
}

func TestParseArchiveDrivePath(t *testing.T) {
	schema := map[string]string{"endpoint": "string", "name": "string", "work_dir": "string"}
	for _, body := range []string{`C:\files\a.tar/dir/`, "C:/files/a.tar/dir/", "/files/a.tar/dir/"} {
		var got string
		ps, err := ParseFactoryString(body, schema, func(path string) { got = path })
		if err != nil || len(ps) != 0 || got != body {
			t.Errorf("%s: got %q, %v, %v", body, got, ps, err)
		}
	}
}
