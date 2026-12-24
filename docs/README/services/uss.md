# uss — UPYUN Storage Service

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/uss/v3.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/uss/v3)
[![Status](https://img.shields.io/badge/status-beta-yellow)](https://github.com/rgglez/go-storage)

Backend for [UPYUN Storage Service (USS)](https://www.upyun.com/products/file-storage).

> **Beta**: implemented but not fully integration-tested.

## Install

```bash
go get github.com/rgglez/go-storage/services/uss/v3
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/uss/v3"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

sto, err := uss.NewStorager(
    ps.WithCredential("hmac:<operator>:<password>"),
    ps.WithName("<service_name>"),
    ps.WithWorkDir("/optional/prefix/"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/uss/v3" // register uss factory
)

store, err := services.NewStoragerFromString(
    "uss://my-service/data/?credential=hmac:operator:password",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `uss` | |
| name | `my-service` | UPYUN service (bucket) name — placed right after `://` |
| work_dir | `/data/` | Optional key prefix |
| `credential` | `hmac:operator:password` | UPYUN operator name and password |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | Use `hmac:<operator>:<password>` |
| `name` | string | Yes | UPYUN service (bucket) name |
| `work_dir` | string | No | Working directory (key prefix). Defaults to `/` |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Multiparter` | Yes | `CompleteMultipart`, `CreateMultipart`, `ListMultipart`, `WriteMultipart` |
| `Direr` | Yes | `CreateDir` |

## Read and write options

Use `ps.WithOffset` and `ps.WithSize` to select a byte range. An explicit zero
size returns zero bytes. The read callback receives only bytes delivered to
the destination. On writes, `ps.WithContentMd5` and `ps.WithContentType`
supply the corresponding HTTP headers.

## Resuming a listing

Save a nonempty `it.ContinuationToken()` after processing an entry. Repeat
the same call with `ps.WithContinuationToken(token)`. Prefix mode scans
through the last path again and requires stable ordering. Directory mode,
`ListModePart` and `ListMultipart` use UPYUN's directory marker after the
last visible entry on a non-final page. Keep the same key and upload ID
when listing parts. The next page may contain only a session manifest.
In that case the iterator skips it and can return `types.IterateDone`.

## Multipart uploads

Use a private working directory and reserve `.go-storage-multipart-v1/`
under it. The adapter stores a manifest and individual parts there.
Ordinary listings hide this directory. The files inherit the service's
access settings, so hiding them does not prevent direct access.

Use zero-based indexes and up to 10,000 parts of 8 MiB each. The last
part can be smaller. Save the key and ID to resume with
`Stat(path, ps.WithMultipartID(id))` and `ListMultipart` from the same
working directory. `ListModePart` discovers sessions from their manifests.

The [UPYUN REST API](https://help.upyun.com/knowledge-base/rest_api/)
needs the total length to initiate a parallel upload. At completion the
adapter downloads each selected part, verifies its size and MD5 and
uploads it again in index order. A single part uses a regular PUT.
Allow for extra storage, requests and transfer charges.

Use `Delete(path, ps.WithMultipartID(id))` to abort. Staged files
remain until completion or cleanup. If cleanup fails after publication,
check the destination and retry cleanup by ID. An interrupted native
upload can remain on UPYUN until it expires.

## References

- [UPYUN USS documentation](https://help.upyun.com/knowledge-base/rest_api/)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/uss/v3)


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
