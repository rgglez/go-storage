package iowrap

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// CopyHTTPRange copies a download and closes the response body. As in
// headers.FormatRange, size zero means the range is open-ended.
func CopyHTTPRange(w io.Writer, resp *http.Response, offset, size int64) (n int64, err error) {
	defer func() {
		if closeErr := resp.Body.Close(); err == nil {
			err = closeErr
		}
	}()
	switch resp.StatusCode {
	case http.StatusPartialContent:
		// A partial response already starts at the requested offset.
		start := "bytes " + strconv.FormatInt(offset, 10) + "-"
		if !strings.HasPrefix(resp.Header.Get("Content-Range"), start) {
			return 0, fmt.Errorf("unexpected Content-Range for offset %d", offset)
		}
	case http.StatusOK:
		// Some servers ignore Range. Discard the prefix without buffering it.
		if _, err = io.CopyN(io.Discard, resp.Body, offset); err == io.EOF {
			return 0, nil
		} else if err != nil {
			return 0, err
		}
	case http.StatusRequestedRangeNotSatisfiable:
		return 0, nil
	default:
		return 0, fmt.Errorf("download failed with HTTP status %d", resp.StatusCode)
	}
	var r io.Reader = resp.Body
	if size > 0 {
		r = io.LimitReader(r, size)
	}
	return io.Copy(w, r)
}
