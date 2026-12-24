// Copyright The go-storage Authors
// SPDX-License-Identifier: Apache-2.0

package tests

import (
	"io"
	"net/http"
	"strconv"
	"sync"
)

// AppendHandler simulates a service that publishes each positional append
// (POST ?append&position=N) at once. It returns the next position in nextHeader
// and rejects any other position with HTTP 409. PUT replaces the whole object.
func AppendHandler(nextHeader string) http.Handler {
	var mu sync.Mutex
	objects := make(map[string][]byte)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		key := r.URL.Path
		data, exists := objects[key]
		switch r.Method {
		case http.MethodPost:
			body, err := io.ReadAll(r.Body)
			position, posErr := strconv.Atoi(r.URL.Query().Get("position"))
			if err != nil || posErr != nil || !r.URL.Query().Has("append") {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if position != len(data) {
				w.WriteHeader(http.StatusConflict)
				return
			}
			objects[key] = append(data, body...)
			w.Header().Set(nextHeader, strconv.Itoa(len(objects[key])))
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			objects[key] = body
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		case http.MethodGet, http.MethodHead:
			if !exists {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if r.URL.Query().Has("symlink") {
				w.WriteHeader(http.StatusBadRequest) // No object is a link.
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			if r.Method == http.MethodGet {
				_, _ = w.Write(data)
			}
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
}
