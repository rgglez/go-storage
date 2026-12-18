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
	"errors"
	"reflect"
	"strings"

	"github.com/rgglez/go-storage/v5/types"
)

// Factory is used to initialize a new service or storage.
//
// We will generate a Factory struct which implement this interface for each service.
type Factory interface {
	// FromString receives the body after the type:// separator.
	// Generated factories accept [name][/work_dir][?key=value&...].
	// See docs/README/CONNECTION.md for legacy endpoint syntax.
	FromString(conn string) (err error)
	// FromMap applies the supplied factory settings. Generated factories
	// accept exact option names and Go types. Invalid input leaves the
	// factory unchanged. A nil or empty map preserves existing settings.
	//
	// The map will be parsed by the following format:
	//
	//   {
	//		"credential": <credential>,
	//		"endpoint": <endpoint>,
	//		"name": <name>,
	//		"work_dir": <work_dir>,
	//		"force_path_style": true
	//   }
	FromMap(m map[string]interface{}) (err error)
	// WithPairs fill factory with data parsed from key-value pairs.
	WithPairs(ps ...types.Pair) (err error)

	// NewServicer will create a new service via already initialized factory.
	//
	// Service should implement `newService() (*Service, error)`
	//
	// It's possible that the factory only support init Storager, but not init Servicer.
	// For example, services like `fs` only have Storager but no Servicer support.
	// We will generate an error for it.
	NewServicer() (srv types.Servicer, err error)
	// NewStorager will create a new storage via already initialized factory.
	//
	// Service should implement `newStorage() (*Storage, error)`
	//
	// It's possible that the factory is OK to NewServicer but not OK to NewStorager.
	// For example, services like `s3` will fail to init a storager will user doesn't input a bucket name.
	// We will generate an error for it.
	NewStorager() (sto types.Storager, err error)
}

// Providers register at init time, before concurrent lookups begin.
var factoryRegistry = make(map[string]func() Factory)

// RegisterFactory registers a prototype. Each lookup starts from a shallow
// copy of the initial configuration. Providers with mutable reference fields
// in their defaults should use RegisterFactoryConstructor instead.
func RegisterFactory(ty string, f Factory) {
	v := reflect.ValueOf(f)
	if v.Kind() != reflect.Pointer {
		// Value implementations are already copied on assignment.
		RegisterFactoryConstructor(ty, func() Factory { return f })
		return
	}
	initial := reflect.New(v.Type().Elem()).Elem()
	if !v.IsNil() {
		initial.Set(v.Elem())
	}
	RegisterFactoryConstructor(ty, func() Factory {
		instance := reflect.New(initial.Type())
		instance.Elem().Set(initial)
		return instance.Interface().(Factory)
	})
}

// RegisterFactoryConstructor registers a function that returns an independent
// factory for each call. Like RegisterFactory, call it only from init.
func RegisterFactoryConstructor(ty string, newFactory func() Factory) {
	factoryRegistry[ty] = newFactory
}

func lookupFactory(ty string) (Factory, error) {
	newFactory, ok := factoryRegistry[ty]
	if !ok {
		return nil, InitError{Op: "new_factory", Type: ty, Err: ErrServiceNotRegistered}
	}
	return newFactory(), nil
}

// NewFactory will create a new factory by service type.
func NewFactory(ty string, ps ...types.Pair) (Factory, error) {
	f, err := lookupFactory(ty)
	if err != nil {
		return nil, err
	}

	err = f.WithPairs(ps...)
	if err != nil {
		return nil, err
	}

	return f, nil
}

// NewFactoryFromString will create a new factory by service type and connection string.
func NewFactoryFromString(conn string, ps ...types.Pair) (Factory, error) {
	ty, value, err := parseConn(conn)
	if err != nil {
		return nil, InitError{Op: "parse_conn", Type: ty, Err: err}
	}

	f, err := lookupFactory(ty)
	if err != nil {
		return nil, err
	}

	err = f.FromString(value)
	if errors.Is(err, ErrConnectionStringInvalid) {
		return nil, InitError{Op: "parse_conn", Type: ty, Err: err}
	}
	if err != nil {
		return nil, err
	}

	err = f.WithPairs(ps...)
	if err != nil {
		return nil, err
	}

	return f, nil
}

// NewFactoryFromMap initializes a registered factory from m, then applies ps
// in order. The last explicit pair for a key takes precedence over the map.
// Invalid map entries are rejected even when a pair would override them.
func NewFactoryFromMap(ty string, m map[string]interface{}, ps ...types.Pair) (Factory, error) {
	f, err := lookupFactory(ty)
	if err != nil {
		return nil, err
	}

	err = f.FromMap(m)
	if err != nil {
		return nil, err
	}

	err = f.WithPairs(ps...)
	if err != nil {
		return nil, err
	}

	return f, nil
}

// NewServicerFromMap creates a service using the options accepted by NewFactoryFromMap.
func NewServicerFromMap(ty string, m map[string]interface{}, ps ...types.Pair) (types.Servicer, error) {
	f, err := NewFactoryFromMap(ty, m, ps...)
	if err != nil {
		return nil, err
	}
	srv, err := f.NewServicer()
	if err != nil {
		return nil, err
	}
	return srv, nil
}

// NewStoragerFromMap creates storage using the options accepted by NewFactoryFromMap.
func NewStoragerFromMap(ty string, m map[string]interface{}, ps ...types.Pair) (types.Storager, error) {
	f, err := NewFactoryFromMap(ty, m, ps...)
	if err != nil {
		return nil, err
	}
	sto, err := f.NewStorager()
	if err != nil {
		return nil, err
	}
	return sto, nil
}

// NewServicer will initiate a new servicer.
func NewServicer(ty string, ps ...types.Pair) (types.Servicer, error) {
	f, err := NewFactory(ty, ps...)
	if err == nil {
		return f.NewServicer()
	}
	if !errors.Is(err, ErrServiceNotRegistered) {
		return nil, err
	}

	// If the factory is not found, we will try to use the compilable logic.
	fn, ok := servicerFnMap[ty]
	if !ok {
		return nil, InitError{Op: "new_servicer", Type: ty, Err: ErrServiceNotRegistered, Pairs: ps}
	}

	return fn(ps...)
}

// NewServicerFromString will create a new service via connection string.
func NewServicerFromString(conn string, ps ...types.Pair) (types.Servicer, error) {
	f, err := NewFactoryFromString(conn, ps...)
	if err == nil {
		return f.NewServicer()
	}
	if !errors.Is(err, ErrServiceNotRegistered) {
		return nil, err
	}

	// If the factory is not found, we will try to use the compilable logic.
	ty, psc, err := parseConnectionString(conn)
	if err != nil {
		return nil, InitError{Op: "new_servicer", Type: ty, Err: err}
	}
	// Append ps after connection string to keep pairs order.
	psc = append(psc, ps...)
	return NewServicer(ty, psc...)
}

// NewStorager will initiate a new storager.
func NewStorager(ty string, ps ...types.Pair) (types.Storager, error) {
	f, err := NewFactory(ty, ps...)
	if err == nil {
		return f.NewStorager()
	}
	if !errors.Is(err, ErrServiceNotRegistered) {
		return nil, err
	}

	// If the factory is not found, we will try to use the compilable logic.
	fn, ok := storagerFnMap[ty]
	if !ok {
		return nil, InitError{Op: "new_storager", Type: ty, Err: ErrServiceNotRegistered, Pairs: ps}
	}

	return fn(ps...)
}

// NewStoragerFromString will create a new storager via connection string.
func NewStoragerFromString(conn string, ps ...types.Pair) (types.Storager, error) {
	f, err := NewFactoryFromString(conn, ps...)
	if err == nil {
		return f.NewStorager()
	}
	if !errors.Is(err, ErrServiceNotRegistered) {
		return nil, err
	}

	// If the factory is not found, we will try to use the compilable logic.
	ty, psc, err := parseConnectionString(conn)
	if err != nil {
		return nil, InitError{Op: "new_storager", Type: ty, Err: err}
	}
	// Append ps after connection string to keep pairs order.
	psc = append(psc, ps...)
	return NewStorager(ty, psc...)
}

func parseConn(conn string) (ty, value string, err error) {
	ty, value, ok := strings.Cut(conn, "://")
	if !ok || ty == "" {
		return "", "", ErrConnectionStringInvalid
	}
	for i, c := range ty {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			continue
		}
		if i == 0 || !(c >= '0' && c <= '9' || strings.ContainsRune("+.-_", c)) {
			return "", "", ErrConnectionStringInvalid
		}
	}
	return ty, value, nil
}
