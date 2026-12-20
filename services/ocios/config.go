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
package ocios

import (
	"bufio"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rgglez/go-storage/v5/services"
)

var (
	regionPattern      = regexp.MustCompile("^[a-z][a-z0-9]*(-[a-z0-9]+)+-[0-9]+$")
	namePattern        = regexp.MustCompile("^[A-Za-z0-9._-]+$")
	fingerprintPattern = regexp.MustCompile("^[a-fA-F0-9:]+$")
)

func validName(name string) bool {
	return name != "." && name != ".." && namePattern.MatchString(name)
}

// Only read API-key credentials from the explicitly selected DEFAULT profile.
// Do not fall back to environment credentials or instance metadata.
func newClient(f *Factory) (*client, error) {
	file, ok := strings.CutPrefix(f.Credential, "file:")
	if !ok || file == "" || !regionPattern.MatchString(f.Location) || (f.Namespace != "" && !validName(f.Namespace)) {
		return nil, services.ErrRestrictionDissatisfied
	}
	profile, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer profile.Close()
	scanner := bufio.NewScanner(profile)
	config := make(map[string]string)
	active := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") {
			active = line == "[DEFAULT]"
			continue
		}
		if !active || line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, errors.New("invalid OCI DEFAULT profile")
		}
		config[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	user, tenancy, fp := config["user"], config["tenancy"], config["fingerprint"]
	path := config["key_file"]
	if !validName(user) || !validName(tenancy) || !fingerprintPattern.MatchString(fp) || path == "" || config["security_token_file"] != "" {
		return nil, fmt.Errorf("%w: expected OCI API key profile", services.ErrRestrictionDissatisfied)
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, path[2:])
	} else if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(file), path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("invalid OCI private key PEM")
	}
	var key *rsa.PrivateKey
	switch block.Type {
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "PRIVATE KEY":
		var parsed any
		parsed, err = x509.ParsePKCS8PrivateKey(block.Bytes)
		key, _ = parsed.(*rsa.PrivateKey)
	}
	if err != nil || key == nil || key.N.BitLen() < 2048 {
		return nil, errors.New("expected an unencrypted RSA API key of at least 2048 bits")
	}
	return &client{endpoint: "https://objectstorage." + f.Location + ".oraclecloud.com", key: key, keyID: tenancy + "/" + user + "/" + fp, namespace: f.Namespace}, nil
}
