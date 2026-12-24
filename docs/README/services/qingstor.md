# qingstor — QingStor Object Storage

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/qingstor/v4.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/qingstor/v4)
[![Status](https://img.shields.io/badge/status-stable-brightgreen)](https://github.com/rgglez/go-storage)

Backend for [QingStor Object Storage](https://www.qingcloud.com/products/qingstor/).

## Install

```bash
go get github.com/rgglez/go-storage/services/qingstor/v4
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/qingstor/v4"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

// Create both Servicer and Storager
srv, sto, err := qingstor.New(
    ps.WithCredential("hmac:<access_key_id>:<secret_access_key>"),
    ps.WithEndpoint("https://qingstor.com"),
    ps.WithName("<bucket_name>"),
    ps.WithLocation("<zone>"),     // e.g. "pek3b", "sh1b"
    ps.WithWorkDir("/optional/prefix/"),
)

// Create Storager only
sto, err := qingstor.NewStorager(
    ps.WithCredential("hmac:<access_key_id>:<secret_access_key>"),
    ps.WithEndpoint("https://qingstor.com"),
    ps.WithName("<bucket_name>"),
    ps.WithLocation("pek3b"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/qingstor/v4" // register qingstor factory
)

store, err := services.NewStoragerFromString(
    "qingstor://my-bucket/data/?credential=hmac:ACCESS_KEY_ID:SECRET_ACCESS_KEY&endpoint=https://qingstor.com&location=pek3b",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `qingstor` | |
| name | `my-bucket` | Bucket name — placed right after `://` |
| work_dir | `/data/` | Optional key prefix |
| `credential` | `hmac:AK:SK` | QingStor access key ID and secret access key |
| `endpoint` | `https://qingstor.com` | QingStor API endpoint |
| `location` | `pek3b` | Required zone (e.g. `pek3b`, `sh1b`) |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | Authentication. Format: `hmac:<access_key_id>:<secret_access_key>` |
| `endpoint` | string | Yes | QingStor API endpoint (e.g. `https://qingstor.com`) |
| `name` | string | Yes | Bucket name |
| `location` | string | Yes | Zone (e.g. `pek3b`, `sh1b`) |
| `work_dir` | string | No | Working directory (key prefix). Defaults to `/` |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Servicer` | Yes | `Create`, `Delete`, `Get`, `List` |
| `Multiparter` | Yes | `CompleteMultipart`, `CreateMultipart`, `ListMultipart`, `WriteMultipart` |
| `Appender` | Yes | `CommitAppend`, `CreateAppend`, `WriteAppend` |
| `Copier` | Yes | `Copy` |
| `Mover` | Yes | `Move` |
| `Direr` | With `pairs.WithEnableVirtualDir()` | `CreateDir` |
| `Linker` | With `pairs.WithEnableVirtualLink()` | `CreateLink` |
| `Fetcher` | Yes | `Fetch` |
| `StorageHTTPSigner` | Yes | `QuerySignHTTPDelete`, `QuerySignHTTPRead`, `QuerySignHTTPWrite` |
| `MultipartHTTPSigner` | Yes | `QuerySignHTTPCompleteMultipart`, `QuerySignHTTPCreateMultipart`, `QuerySignHTTPListMultipart`, `QuerySignHTTPWriteMultipart` |

## Appending

`CreateAppend` deletes any existing object and stores an empty appendable one.
Each `WriteAppend` sends the current position and stores the next one returned
by QingStor. `CommitAppend` sends no request. A local HTTP receiver checked this
flow. Visibility before the commit still needs a check against QingStor. See the [append lifecycle](../ARCHITECTURE.md#35-append-lifecycle).

## Resuming a listing

After processing the last entry on a page, save a nonempty
`it.ContinuationToken()`. Repeat the same call with the same path and
options and add `ps.WithContinuationToken(token)`.

Object listings by prefix or directory follow `has_more`, including pages
containing only directory prefixes. In `ListModePart` the token includes both
the key and the upload ID. For buckets, keep the location and ordering stable
because `Servicer.List` resumes by offset.

`ListMultipart` returns no checkpoint. SDK v4.4.0 exposes a count and a list of
parts, without a next marker. The internal offset cannot reliably identify a
position among nonconsecutive part numbers.

## Signed requests

Use `sto.QuerySignHTTPRead(key, 5*time.Minute)` to prepare a signed GET.
The request grants temporary access under the signer's permissions. The
object's public access settings stay unchanged. See the [read example](../../../README.md#http-read-requests).

In addition to reads and writes, the adapter signs deletion and multipart
requests. Use a lifetime of at least one second for these operations.
The SDK encodes the expiration as a Unix timestamp in seconds.

1. Send the POST from `QuerySignHTTPCreateMultipart` and save the upload ID.
2. Use `sto.Create(key, ps.WithMultipartID(id))` to refer to the upload.
3. For each PUT from `QuerySignHTTPWriteMultipart`, attach exactly the declared
   bytes to `req.Body`. Preserve all headers, including `Content-MD5` when set.
4. Use `QuerySignHTTPListMultipart` to list the parts before completion.

QingStor receives part number 0 for index 0. Pass the part sizes and ETags
to `QuerySignHTTPCompleteMultipart` and send its JSON body unchanged.

To abort, use `QuerySignHTTPDelete` with `ps.WithMultipartID(id)`. Omitting
that option deletes the published object. An empty ID is rejected.
Keep signed URLs private. [Local tests](../../../services/qingstor/signed_multipart_test.go)
sent the requests to an HTTP receiver with synthetic credentials.
[Provider verification](../CONTRIBUTING.md#checks-that-need-provider-access)
is still pending.

## References

- [QingStor documentation](https://docsv4.qingcloud.com/user_guide/storage/object_storage/)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/qingstor/v4)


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
