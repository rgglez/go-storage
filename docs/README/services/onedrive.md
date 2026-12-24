# onedrive — Microsoft OneDrive

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/onedrive.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/onedrive)
[![Status](https://img.shields.io/badge/status-alpha-red)](https://github.com/rgglez/go-storage)

Backend for [Microsoft OneDrive](https://www.microsoft.com/en-ww/microsoft-365/onedrive/online-cloud-storage).

> **Alpha**: still under active development; API may change and some operations may not be implemented.

## Install

```bash
go get github.com/rgglez/go-storage/services/onedrive
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/onedrive"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

sto, err := onedrive.NewStorager(
    ps.WithCredential("base64:<base64_encoded_access_token>"),
    ps.WithWorkDir("/optional/folder/"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/onedrive" // register onedrive factory
)

store, err := services.NewStoragerFromString(
    "onedrive:///Documents/?credential=file:/path/to/token",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `onedrive` | |
| work_dir | `/Documents/` | Optional folder path inside OneDrive |
| `credential` | `file:/path/to/token` | Microsoft Graph OAuth2 access token |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | OAuth2 access token from `file:/path/to/token` or `base64:<base64_encoded_access_token>` |
| `work_dir` | string | No | Working directory path in OneDrive. Defaults to `/` |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |

## Read and write options

Use `ps.WithOffset` and `ps.WithSize` to select a byte range. The read callback
receives only the bytes delivered to the destination. An explicit zero size
returns zero bytes.

Writes use an upload session for nonempty files. Each fragment carries the
requested content type. Empty files use a direct upload. A whole-file
`ps.WithContentMd5` or a description on an empty upload returns an error
matching `services.ErrCapabilityInsufficient` before the upload starts.

## References

- [Microsoft OneDrive API documentation](https://learn.microsoft.com/en-us/onedrive/developer/rest-api/)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/onedrive)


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
