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
package services

import (
	"strings"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

type (
	// NewServicerFunc is a function that can initiate a new servicer.
	NewServicerFunc func(ps ...types.Pair) (types.Servicer, error)
	// NewStoragerFunc is a function that can initiate a new storager.
	NewStoragerFunc func(ps ...types.Pair) (types.Storager, error)
)

var (
	servicerFnMap map[string]NewServicerFunc
	storagerFnMap map[string]NewStoragerFunc
)

// RegisterServicer will register a servicer.
func RegisterServicer(ty string, fn NewServicerFunc) {
	servicerFnMap[ty] = fn
}

// RegisterStorager will register a storager.
func RegisterStorager(ty string, fn NewStoragerFunc) {
	storagerFnMap[ty] = fn
}

func init() {
	servicerFnMap = make(map[string]NewServicerFunc)
	storagerFnMap = make(map[string]NewStoragerFunc)
}

var (
	servicePairMaps map[string]map[string]string
)

// RegisterSchema will register a service's pair map.
//
// Users SHOULD NOT call this function.
func RegisterSchema(ty string, m map[string]string) {
	servicePairMaps[ty] = m
}

var (
	// ErrConnectionStringInvalid means the connection string is invalid.
	ErrConnectionStringInvalid = NewErrorCode("connection string is invalid")
)

// <type>://[<name>][<work_dir>][?key1=value1&...&keyN=valueN]
func parseConnectionString(conn string) (string, []types.Pair, error) {
	ty, body, err := parseConn(conn)
	if err != nil {
		return "", nil, err
	}
	schema, ok := servicePairMaps[ty]
	if !ok {
		return ty, nil, ErrServiceNotRegistered
	}

	// Old registrations always use the canonical path, even when the
	// schema lists only query options.
	path, query, _ := strings.Cut(body, "?")
	name, dir := splitPath(path)
	var ps []types.Pair
	if name != "" {
		ps = append(ps, pairs.WithName(name))
	}
	if dir != "" {
		ps = append(ps, pairs.WithWorkDir(dir))
	}
	ps, err = appendQuery(ps, query, schema)
	return ty, ps, err
}

func init() {
	servicePairMaps = make(map[string]map[string]string)
}
