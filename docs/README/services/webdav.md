# webdav — WebDAV

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/webdav.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/webdav)
[![Status](https://img.shields.io/badge/status-beta-yellow)](https://github.com/rgglez/go-storage)

The adapter uses Go's HTTP client and WebDAV methods. It has been tested with
rclone 1.70.3 on Linux. See the [module](../../../services/webdav/go.mod)
for the import path. The following examples use the current checkout.

## Usage

```go
import (
    "os"

    "github.com/rgglez/go-storage/services/webdav"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

func preview() error {
    store, err := webdav.NewStorager(
        ps.WithEndpoint("https://dav.example.com/remote.php/dav/files/user/"),
        ps.WithCredential(os.Getenv("STORAGE_WEBDAV_CREDENTIAL")),
        ps.WithWorkDir("/docs/"),
    )
    if err != nil {
        return err
    }
    _, err = store.Read("hello.txt", os.Stdout, ps.WithSize(80))
    return err
}
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/webdav" // register webdav factory
)

func listDocs() error {
    store, err := services.NewStoragerFromString(
        "webdav:///docs/?endpoint=https://dav.example.com/remote.php/dav/files/user/&credential=basic:myuser:mypassword",
    )
    if err != nil {
        return err
    }
    _, err = store.List("")
    return err
}
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `webdav` | |
| work_dir | `/docs/` | Optional working directory path |
| `endpoint` | `https://dav.example.com/...` | WebDAV server base URL |
| `credential` | `basic:user:pass` | Basic authentication credentials |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `endpoint` | string | Yes | WebDAV server base URL |
| `credential` | string | Yes | Authentication. Format: `basic:<user>:<password>` |
| `work_dir` | string | No | Working directory path. Defaults to `/` |

Use an existing collection as the endpoint. The working directory must also
exist. The constructor validates configuration locally. The first request
checks the credentials. Use HTTPS outside a local test network and supply the
final URL directly. Redirects are rejected. Keep credentials out of logs and
percent-encode reserved query characters such as `&` in connection strings.

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Copier` | Yes | `Copy` |
| `Mover` | Yes | `Move` |
| `Direr` | Yes | `CreateDir` |

- `Metadata` exposes the base URL and working directory. Paths are relative
  to that directory. Absolute paths must include it. Pass decoded filenames.
  `Create` builds an object handle locally.
- `Stat` and `List` use PROPFIND. Listings return immediate children, with
  `ListModeDir` as the default. They require one complete Depth 1 response.
  The adapter does not provide recursive prefix listings or resume tokens.
- `Read` supports byte ranges and callbacks. If a server ignores Range,
  the client discards the prefix and limits the bytes copied locally.
- `Write` prepares exactly the declared input length before sending PUT.
  The callback counts bytes read from the input. Inputs above 8 MiB use a
  local temporary file. A short input fails before replacing an existing file.
- `CreateDir` creates missing parents. Writing, copying and moving files
  also create missing parents. COPY and MOVE run on the server and can
  replace files. Directory transfers are unsupported.
- Use `pairs.WithObjectMode(types.ModeDir)` to delete an empty directory.
  The adapter refuses to delete the working directory or a collection with
  visible children. The checks and mutations are separate requests. Avoid
  concurrent changes to the same paths. WebDAV DELETE can be recursive,
  and the adapter does not acquire locks.

## Integration tests

The [suite](../../../services/webdav/tests/storage_test.go) creates a unique
collection under the configured endpoint for each test. It removes that
collection and its contents on cleanup. Use a disposable endpoint with
permission to create and delete collections. Inspect any leftovers after an
interrupted run. The tests use the endpoint directly, independently of the
example's optional `STORAGE_WEBDAV_WORK_DIR`.

From `services/webdav`, with the [local rclone server](../../../ENTORNO-PRUEBAS.md#67-webdav-mediante-rclone) running, use the lab settings below.

```bash
export STORAGE_WEBDAV_ENDPOINT=http://127.0.0.1:8082
export STORAGE_WEBDAV_CREDENTIAL=basic:lab:local-dav
go run ./examples/basic
STORAGE_WEBDAV_INTEGRATION_TEST=on go test -race -count=1 ./...
```

The [HTTP tests](../../../services/webdav/storage_test.go) also run without
rclone. They cover malformed replies, authentication, range handling,
cancellation and errors inside a multi-status response.

## References

- [WebDAV RFC 4918](https://www.rfc-editor.org/rfc/rfc4918.html)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/webdav)


## License

Copyright 2024 go-storage authors

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
