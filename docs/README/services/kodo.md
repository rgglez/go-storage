# kodo — Qiniu Kodo

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/kodo/v3.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/kodo/v3)
[![Status](https://img.shields.io/badge/status-stable-brightgreen)](https://github.com/rgglez/go-storage)

Backend for [Qiniu Kodo Object Storage](https://www.qiniu.com/en/products/kodo).

## Install

```bash
go get github.com/rgglez/go-storage/services/kodo/v3
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/kodo/v3"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

// Create both Servicer and Storager
srv, sto, err := kodo.New(
    ps.WithCredential("hmac:<access_key>:<secret_key>"),
    ps.WithName("<bucket_name>"),
    ps.WithEndpoint("https://cdn.example.com"),
    ps.WithWorkDir("/optional/prefix/"),
)

// Create Storager only
sto, err := kodo.NewStorager(
    ps.WithCredential("hmac:<access_key>:<secret_key>"),
    ps.WithName("<bucket_name>"),
    ps.WithEndpoint("https://cdn.example.com"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/kodo/v3" // register kodo factory
)

store, err := services.NewStoragerFromString(
    "kodo://my-bucket/data/?credential=hmac:ACCESS_KEY:SECRET_KEY&endpoint=https://cdn.example.com",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `kodo` | |
| name | `my-bucket` | Bucket name — placed right after `://` |
| work_dir | `/data/` | Optional key prefix |
| `credential` | `hmac:AK:SK` | Qiniu access key and secret key |
| `endpoint` | `https://cdn.example.com` | Replace with the domain configured for the bucket. |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | Authentication. Format: `hmac:<access_key>:<secret_key>` |
| `name` | string | Yes | Bucket name |
| `endpoint` | string | Yes for storage | HTTP or HTTPS domain for the bucket |
| `work_dir` | string | No | Working directory (key prefix). Defaults to `/` |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Servicer` | Yes | `Create`, `Delete`, `Get`, `List` |
| `Multiparter` | Yes | `CompleteMultipart`, `CreateMultipart`, `ListMultipart`, `WriteMultipart` |
| `Direr` | With `pairs.WithEnableVirtualDir()` | `CreateDir` |

## Resuming a listing

After processing the last entry on a page, save a nonempty
`it.ContinuationToken()`. Repeat the same call with the same path and
options and add `ps.WithContinuationToken(token)`.

Prefix and directory listings use the marker returned by `ListFiles`.
`ListMultipart` resumes the parts of the same key and upload ID.
`ListModePart` searches the current client's pending sessions. Its results
depend on local state, so it exposes no checkpoint and rejects a nonempty
token. The SDK returns buckets in one response.

## Multipart uploads

The SDK discovers the regional [v2 upload endpoint](https://developer.qiniu.com/products/kodo/development-guidelines/upload-types/8-multipartupload).
Configure `endpoint` for downloads. Use zero-based indexes, up to 10,000
parts, and sizes from 1 MiB to 1 GiB. The final part can be smaller.
Parts larger than 8 MiB use a temporary file on the client. Pass
`ps.WithContentType` to `CompleteMultipart` to set the final MIME type.

Save the key and upload ID. Kodo [lists parts by ID](https://developer.qiniu.com/products/kodo/rs/multipartupload-interface/4-listparts).
`ListModePart` checks only uploads created or resumed by this client.
After a restart, use `Stat(path, ps.WithMultipartID(id))` followed by
`ListMultipart` to recover the parts before the ID expires. Use
`Delete(path, ps.WithMultipartID(id))` to abort the upload.

## References

- [Qiniu Kodo documentation](https://developer.qiniu.com/kodo)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/kodo/v3)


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
