package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

//go:embed probe.go.tmpl
var program string

type observation struct {
	status   string
	features map[string]bool
}

func probe(dir string) (map[string]observation, error) {
	tmp, err := os.MkdirTemp("", "go-storage-probe-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if err := os.WriteFile(filepath.Join(tmp, "empty.tar"), make([]byte, 1024), 0600); err != nil {
		return nil, err
	}
	mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return nil, err
	}
	match := regexp.MustCompile(`(?m)^module\s+([^\s]+)`).FindSubmatch(mod)
	if match == nil {
		return nil, fmt.Errorf("missing module path in %s", dir)
	}
	module := string(match[1])
	src := filepath.Join(tmp, "main.go")
	if err := os.WriteFile(src, []byte(strings.Replace(program, "PROVIDER", module, 1)), 0600); err != nil {
		return nil, err
	}
	cmd := exec.Command("go", "run", "-mod=readonly", "-buildvcs=false", src, tmp)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "GOPROXY=off", "AWS_EC2_METADATA_DISABLED=true",
		"AWS_CONFIG_FILE="+filepath.Join(tmp, "config"), "AWS_SHARED_CREDENTIALS_FILE="+filepath.Join(tmp, "credentials"))
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(out, &values); err != nil {
		return nil, err
	}
	result := map[string]observation{}
	for _, kind := range []string{"Factory", "FromString", "Defaults", "Service", "Storage"} {
		var o observation
		if err := json.Unmarshal(values[kind], &o.status); err != nil {
			if err := json.Unmarshal(values[kind], &o.features); err != nil {
				return nil, fmt.Errorf("%s: %w", kind, err)
			}
			o.status = "ok"
		}
		result[kind] = o
	}
	return result, nil
}
