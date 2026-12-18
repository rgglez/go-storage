package services

import (
	"errors"
	"testing"

	"github.com/rgglez/go-storage/v5/types"
)

func TestIncompleteConnection(t *testing.T) {
	for _, conn := range []string{"memory:", "memory:/", "memory:x/", "memory", "://"} {
		if _, _, err := parseConn(conn); err == nil {
			t.Errorf("accepted %q", conn)
		}
	}
	if ty, body, err := parseConn("memory://"); ty != "memory" || body != "" || err != nil {
		t.Fatalf("empty options: %q %q %v", ty, body, err)
	}
}

type testFactory struct {
	Factory
	name string
}

func (f *testFactory) FromMap(m map[string]interface{}) error {
	f.name = m["name"].(string)
	return nil
}
func (f *testFactory) WithPairs(...types.Pair) error { return nil }

func TestFactoryPrototype(t *testing.T) {
	const key = "test-prototype"
	defer delete(factoryRegistry, key)
	prototype := &testFactory{name: "default"}
	RegisterFactory(key, prototype)
	first, err := NewFactoryFromMap(key, map[string]interface{}{"name": "first"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewFactory(key)
	if err != nil {
		t.Fatal(err)
	}
	if prototype.name != "default" || second.(*testFactory).name != "default" || first.(*testFactory).name != "first" {
		t.Error("factory settings leaked")
	}
}

func TestMapConstructorsUnknownType(t *testing.T) {
	const ty = "factory-not-registered"
	if s, err := NewServicerFromMap(ty, nil); s != nil || !errors.Is(err, ErrServiceNotRegistered) {
		t.Fatalf("NewServicerFromMap: %v", err)
	}
	if s, err := NewStoragerFromMap(ty, nil); s != nil || !errors.Is(err, ErrServiceNotRegistered) {
		t.Fatalf("NewStoragerFromMap: %v", err)
	}
}
