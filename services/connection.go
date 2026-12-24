package services

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rgglez/go-storage/v5/pairs"
	"github.com/rgglez/go-storage/v5/types"
)

// ParseFactoryString decodes a connection body for generated factories.
// The schema maps normalized option names to Go types. A provider with a
// custom path (e.g. TAR) receives it only after all options validate.
func ParseFactoryString(body string, schema map[string]string, parsePath func(string)) ([]types.Pair, error) {
	path, query, _ := strings.Cut(body, "?")
	head, dir := splitPath(path)
	if parsePath != nil && len(path) > 2 && path[1] == ':' && strings.ContainsRune(`/\`, rune(path[2])) {
		head, dir = "", path // A Windows drive, not an endpoint.
	}
	hasName := schema["name"] != "" && parsePath == nil
	hasEndpoint := schema["endpoint"] != ""
	hasCredential := schema["credential"] != ""
	var ps []types.Pair

	// A bare host and a dotted bucket name are indistinguishable. Prefer
	// the documented name unless an explicit legacy marker is present.
	name := head
	if head != "" && (!hasName || strings.ContainsAny(head, "@:")) {
		switch {
		case hasEndpoint:
			cred, ep, rest, err := splitEndpoint(head, dir)
			if err != nil || (cred != "" && !hasCredential) {
				return nil, ErrConnectionStringInvalid
			}
			if cred != "" {
				ps = append(ps, pairs.WithCredential(cred))
			}
			ps = append(ps, pairs.WithEndpoint(ep))
			dir = rest
		case hasCredential:
			ps = append(ps, pairs.WithCredential(head))
		default:
			return nil, ErrConnectionStringInvalid
		}
		name = ""
		if hasName && dir != "" {
			// Legacy connections reserve the first path segment for the name.
			name, dir = splitPath(dir[1:])
		}
	}
	if name != "" {
		ps = append(ps, pairs.WithName(name))
	}
	if dir != "" && parsePath == nil {
		ps = append(ps, pairs.WithWorkDir(dir))
	}
	ps, err := appendQuery(ps, query, schema)
	if err != nil {
		return nil, err
	}
	if parsePath != nil && dir != "" {
		parsePath(dir)
	}
	return ps, nil
}

// splitEndpoint accepts [credential@]host:port, protocol:host and
// protocol://host. Protocol and port validation belongs to each provider.
func splitEndpoint(head, dir string) (credential, endpoint, rest string, err error) {
	credential, endpoint, hasAt := strings.Cut(head, "@")
	if !hasAt {
		credential, endpoint = "", head
	} else if credential == "" || endpoint == "" || strings.Contains(endpoint, "@") {
		return "", "", "", ErrConnectionStringInvalid
	}
	if strings.HasSuffix(endpoint, ":") {
		authority, ok := strings.CutPrefix(dir, "//")
		host, path := splitPath(authority)
		if !ok || host == "" || strings.Contains(host, "@") {
			return "", "", "", ErrConnectionStringInvalid
		}
		endpoint, dir = endpoint+"//"+host, path
	}
	return credential, endpoint, dir, nil
}

// splitPath keeps the leading slash and all separators in the prefix.
func splitPath(path string) (string, string) {
	if i := strings.IndexByte(path, '/'); i >= 0 {
		return path[:i], path[i:]
	}
	return path, ""
}

func appendQuery(ps []types.Pair, query string, schema map[string]string) ([]types.Pair, error) {
	for _, field := range strings.Split(query, "&") {
		if field == "" {
			continue
		}
		key, raw, assigned := strings.Cut(field, "=")
		typ, ok := schema[key]
		if !ok || (!assigned && typ != "bool") {
			return nil, ErrConnectionStringInvalid
		}
		if !assigned {
			raw = "true"
		}
		// Credentials and base64 data can contain literal '+' characters.
		value, err := url.PathUnescape(raw)
		if err != nil {
			return nil, ErrConnectionStringInvalid
		}
		p := types.Pair{Key: key}
		switch typ {
		case "string":
			p.Value = value
		case "bool":
			p.Value, err = strconv.ParseBool(value)
		case "int":
			var n int64
			n, err = strconv.ParseInt(value, 0, strconv.IntSize)
			p.Value = int(n)
		case "int64":
			p.Value, err = strconv.ParseInt(value, 0, 64)
		case "uint64":
			p.Value, err = strconv.ParseUint(value, 0, 64)
		case "[]byte":
			encoding := base64.RawStdEncoding
			if strings.HasSuffix(value, "=") {
				encoding = base64.StdEncoding
			}
			p.Value, err = encoding.DecodeString(value)
		case "time.Duration":
			p.Value, err = time.ParseDuration(value)
			if err != nil {
				var ns int64
				ns, err = strconv.ParseInt(value, 0, 64)
				p.Value = time.Duration(ns)
			}
		default:
			return nil, ErrConnectionStringInvalid
		}
		if err != nil {
			// Conversion errors may contain credentials or other raw values.
			return nil, fmt.Errorf("%w: expected %s for %s", ErrConnectionStringInvalid, typ, key)
		}
		ps = append(ps, p)
	}
	return ps, nil
}
