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

// Run this file from the Storj server module. The adapter is built in its
// own module to keep the server's dependencies out of the client build.
package planet_test

import (
	"flag"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"storj.io/common/testcontext"
	"storj.io/storj/private/testplanet"
)

// Use a private Unix socket and a temporary PostgreSQL data directory.
// Ignore any database URLs inherited from the caller.
func TestLocalPlanet(t *testing.T) {
	module := os.Getenv("GO_STORAGE_STORJ_DIR")
	if !filepath.IsAbs(module) {
		t.Fatal("set GO_STORAGE_STORJ_DIR to the absolute path of services/storj")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "adapter.test")
	build := exec.Command("go", "test", "-mod=readonly", "-race", "-c", "-o", binary, "./tests")
	build.Dir = module
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("adapter build: %v %s", err, out)
	}

	data := filepath.Join(dir, "pg")
	run := func(name string, args ...string) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", name, err, out)
		}
	}
	run("initdb", "-D", data, "-U", "tester", "--auth-local=trust", "--auth-host=reject", "--no-locale", "--encoding=UTF8")
	run("pg_ctl", "-D", data, "-l", filepath.Join(dir, "postgres.log"), "-o", "-F -h '' -k .", "-w", "start")
	t.Cleanup(func() { run("pg_ctl", "-D", data, "-m", "fast", "-w", "stop") })
	dsn := "postgres://tester@/postgres?sslmode=disable&host=" + url.QueryEscape(data)
	for name, value := range map[string]string{"postgres-test-db": dsn, "cockroach-test-db": "omit", "spanner-test-db": "omit"} {
		if err := flag.Set(name, value); err != nil {
			t.Fatal(err)
		}
	}
	ran := false
	// Use the TCP transport. The server's quic-go v0.53.0 panics on
	// session ticket handling with Go 1.27.5.
	testplanet.Run(t, testplanet.Config{
		NonParallel:      true,
		SatelliteCount:   1,
		StorageNodeCount: 4,
		UplinkCount:      1,
		Host:             "127.0.0.1",
		Timeout:          3 * time.Minute,
		Reconfigure:      testplanet.DisableQUIC,
	}, func(t *testing.T, ctx *testcontext.Context, p *testplanet.Planet) {
		sat, client := p.Satellites[0], p.Uplinks[0]
		grant, err := client.Access[sat.ID()].Serialize()
		if err != nil {
			t.Fatal(err)
		}
		const name = "gostorage-test"
		if err := client.CreateBucket(ctx, sat, name); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, binary, "-test.v", "-test.timeout=2m")
		cmd.Dir = module
		cmd.Env = append(os.Environ(), "STORAGE_STORJ_SERVICE_TEST=on", "STORAGE_STORJ_INTEGRATION_TEST=on", "STORAGE_STORJ_NAME="+name, "STORAGE_STORJ_CREDENTIAL=apikey:"+grant)
		out, err := cmd.CombinedOutput()
		t.Log(strings.ReplaceAll(string(out), grant, "[redacted]"))
		if err != nil {
			t.Fatal(err)
		}
		ran = true
	})
	if !ran {
		t.Error("Storj integration did not complete")
	}
}
