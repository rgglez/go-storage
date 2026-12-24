# bos — Baidu Object Storage

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/bos/v2.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/bos/v2)
[![Status](https://img.shields.io/badge/status-stable-brightgreen)](https://github.com/rgglez/go-storage)

Backend for [Baidu Object Storage (BOS)](https://cloud.baidu.com/product/bos.html).

## Install

```bash
go get github.com/rgglez/go-storage/services/bos/v2
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/bos/v2"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

// Create both Servicer and Storager
srv, sto, err := bos.New(
    ps.WithCredential("hmac:<access_key>:<secret_key>"),
    ps.WithEndpoint("https://bj.bcebos.com"),
    ps.WithName("<bucket_name>"),
    ps.WithWorkDir("/optional/prefix/"),
)

// Create Storager only
sto, err := bos.NewStorager(
    ps.WithCredential("hmac:<access_key>:<secret_key>"),
    ps.WithEndpoint("https://bj.bcebos.com"),
    ps.WithName("<bucket_name>"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/bos/v2" // register bos factory
)

store, err := services.NewStoragerFromString(
    "bos://my-bucket/data/?credential=hmac:ACCESS_KEY:SECRET_KEY&endpoint=https://bj.bcebos.com",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `bos` | |
| name | `my-bucket` | Bucket name — placed right after `://` |
| work_dir | `/data/` | Optional key prefix |
| `credential` | `hmac:AK:SK` | Baidu Cloud access key and secret key |
| `endpoint` | `https://bj.bcebos.com` | BOS regional endpoint |
| `location` | `bj` | Optional region (`bj`, `gz`, `su`) |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | Authentication. Format: `hmac:<access_key>:<secret_key>` |
| `endpoint` | string | Yes | BOS endpoint URL (e.g. `https://bj.bcebos.com`) |
| `name` | string | Yes | Bucket name |
| `work_dir` | string | No | Working directory (key prefix). Defaults to `/` |
| `location` | string | No | Region (e.g. `bj`, `gz`, `su`) |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Servicer` | Yes | `Create`, `Delete`, `Get`, `List` |
| `Multiparter` | Yes | `CompleteMultipart`, `CreateMultipart`, `ListMultipart`, `WriteMultipart` |
| `Appender` | Yes | `CommitAppend`, `CreateAppend`, `WriteAppend` |

## Resuming a listing

After processing the last entry on a page, save a nonempty
`it.ContinuationToken()`. Repeat the same call with the same path and
options and add `ps.WithContinuationToken(token)`.

Prefix and directory listings use the next object marker. `ListMultipart`
resumes the parts of the same key and upload ID. Bucket listings use one
response. For pending uploads, the SDK only supports a key marker. It cannot
distinguish two uploads of the same key at a page boundary. `ListModePart`
therefore provides no checkpoint and rejects a nonempty token.

## Multipart uploads and appends

Use zero-based part indexes and keep the upload ID. To resume, call
`Stat(path, ps.WithMultipartID(id))` and then `ListMultipart`. Use the same
option with `Delete` to abort without deleting the published object.
The adapter accepts up to 10,000 parts of up to 5 GiB each. Allow at least
100 KiB for each [non-final part](https://intl.cloud.baidu.com/en/doc/BOS/s/6l8n0sdvy-intl-en).

**`CreateAppend` replaces any existing object at the key.** It starts with
an empty [AppendObject](https://cloud.baidu.com/doc/BOS/s/pkcafu76j).
Each successful `WriteAppend` is immediately visible. The adapter sends
the expected offset even on the first write and advances it only after
BOS confirms the new offset. `CommitAppend` marks the handle as readable.

The adapter prepares parts and append bodies larger than 8 MiB in local
temporary files. It serializes SDK requests across BOS clients because
v0.9.183 changes a shared HTTP timeout. A context can cancel the wait for
a slot, but cannot interrupt an SDK request already in flight.

## References

- [Baidu Object Storage documentation](https://cloud.baidu.com/doc/BOS/index.html)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/bos/v2)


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
