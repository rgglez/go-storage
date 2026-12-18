# webdav — WebDAV

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/webdav.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/webdav)
[![Status](https://img.shields.io/badge/status-stub-lightgrey)](https://github.com/rgglez/go-storage)

Backend for [WebDAV](http://www.webdav.org/) protocol servers (e.g. Nextcloud, ownCloud, Apache with WebDAV module).

> **Stub** — `NewStorager` returns an error that matches `types.ErrNotImplemented`.
> The examples and configuration below describe the planned API.

## Install

```bash
go get github.com/rgglez/go-storage/services/webdav
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/webdav"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

sto, err := webdav.NewStorager(
    ps.WithEndpoint("https://dav.example.com/remote.php/dav/files/user/"),
    ps.WithCredential("basic:<username>:<password>"),
    ps.WithWorkDir("/optional/folder/"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/webdav" // register webdav factory
)

store, err := services.NewStoragerFromString(
    "webdav:///docs/?endpoint=https://dav.example.com/remote.php/dav/files/user/&credential=basic:myuser:mypassword",
)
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

## Supported Interfaces

| Interface | Supported |
|-----------|-----------|
| `Storager` | No |

## References

- [WebDAV RFC 4918](https://tools.ietf.org/html/rfc4918)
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
