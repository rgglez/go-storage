package iowrap

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
)

type trackedBody struct {
	io.Reader
	closed bool
	err    error
}

func (b *trackedBody) Close() error { b.closed = true; return b.err }

type failingWriter struct{}

func (failingWriter) Write(p []byte) (int, error) { return 1, io.ErrClosedPipe }

func TestCopyHTTPRange(t *testing.T) {
	for _, tt := range []struct {
		name         string
		code         int
		header, data string
		offset, size int64
		want         string
		bad          bool
	}{
		{"partial", 206, "bytes 2-3/6", "cd", 2, 2, "cd", false},
		{"full response", 200, "", "abcdef", 2, 2, "cd", false},
		{"oversized", 200, "", "abcdef", 2, 20, "cdef", false},
		{"open", 200, "", "abcdef", 2, 0, "cdef", false},
		{"past end", 200, "", "abcdef", 8, 1, "", false},
		{"unsatisfiable", 416, "", "error", 8, 1, "", false},
		{"wrong offset", 206, "bytes 3-4/6", "de", 2, 2, "", true},
		{"failure", 500, "", "error", 0, 0, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := &trackedBody{Reader: iotest.OneByteReader(strings.NewReader(tt.data))}
			resp := &http.Response{StatusCode: tt.code, Header: http.Header{"Content-Range": {tt.header}}, Body: body}
			var out bytes.Buffer
			n, err := CopyHTTPRange(&out, resp, tt.offset, tt.size)
			if (err != nil) != tt.bad || n != int64(len(tt.want)) || out.String() != tt.want || !body.closed {
				t.Fatalf("output %q count %d closed %v err %v", out.String(), n, body.closed, err)
			}
		})
	}
}
func TestCopyHTTPRangeErrors(t *testing.T) {
	closeErr := errors.New("close")
	for _, tt := range []struct {
		w    io.Writer
		want error
		n    int64
	}{{io.Discard, closeErr, 3}, {failingWriter{}, io.ErrClosedPipe, 1}} {
		b := &trackedBody{Reader: strings.NewReader("abc"), err: closeErr}
		n, err := CopyHTTPRange(tt.w, &http.Response{Body: b, StatusCode: 200}, 0, 0)
		if n != tt.n || err != tt.want || !b.closed {
			t.Fatalf("count %d closed %v err %v", n, b.closed, err)
		}
	}
}
