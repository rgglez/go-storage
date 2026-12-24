# minio — MinIO

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/minio.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/minio)
[![Status](https://img.shields.io/badge/status-stable-brightgreen)](https://github.com/rgglez/go-storage)

Backend for [MinIO](https://min.io) object storage.

## Install

```bash
go get github.com/rgglez/go-storage/services/minio
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/minio"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

// Create both Servicer and Storager
srv, sto, err := minio.New(
    ps.WithCredential("hmac:<access_key>:<secret_key>"),
    ps.WithEndpoint("http:localhost:9000"),
    ps.WithName("<bucket_name>"),
    ps.WithWorkDir("/optional/prefix/"),
)

// Create Storager only
sto, err := minio.NewStorager(
    ps.WithCredential("hmac:<access_key>:<secret_key>"),
    ps.WithEndpoint("http:localhost:9000"),
    ps.WithName("<bucket_name>"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/minio" // register minio factory
)

// Local MinIO instance
store, err := services.NewStoragerFromString(
    "minio://my-bucket/data/?credential=hmac:ACCESS_KEY:SECRET_KEY&endpoint=http:localhost:9000",
)

// Remote MinIO with TLS
store, err := services.NewStoragerFromString(
    "minio://my-bucket/?credential=hmac:ACCESS_KEY:SECRET_KEY&endpoint=https:minio.example.com:9000",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `minio` | |
| name | `my-bucket` | Bucket name — placed right after `://` |
| work_dir | `/data/` | Optional key prefix |
| `credential` | `hmac:AK:SK` | MinIO access key and secret key |
| `endpoint` | `http:localhost:9000` | MinIO server address |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | Authentication. Format: `hmac:<access_key>:<secret_key>` |
| `endpoint` | string | Yes | MinIO server address. Format: `http:<host>:<port>` or `https:<host>:<port>` |
| `name` | string | Yes | Bucket name |
| `work_dir` | string | No | Working directory (key prefix). Defaults to `/` |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Servicer` | Yes | `Create`, `Delete`, `Get`, `List` |
| `Multiparter` | Yes | `CompleteMultipart`, `CreateMultipart`, `ListMultipart`, `WriteMultipart` |
| `Copier` | Yes | `Copy` |

## Resuming a listing

After processing the last entry on a page, save a nonempty
`it.ContinuationToken()`. Repeat the same call with the same path and
options and add `ps.WithContinuationToken(token)`.

Prefix and directory listings request up to 200 entries per page. MinIO
returns files and common prefixes separately. The checkpoint follows the last
entry from both groups. `ListModePart` preserves the key and upload ID
together. `ListMultipart` resumes the parts of the same upload. The SDK
returns buckets in one response.

## Writing and reading objects

`Write` accepts `ps.WithContentType`, `minio.WithStorageClass` and
`ps.WithContentMd5`. With an MD5 digest, the adapter sends one `PutObject`
request that carries it. The server rejects content that does not match, and
S3 limits that request to 5 GiB. Without a digest, the SDK can split large writes
into parts itself. A reader that ends before `size` bytes makes the write fail
without publishing the object.

`Read` accepts `ps.WithOffset` and `ps.WithSize`. If both the copy and closing the
response fail, the caller receives the copy error.

## Server-side copy

`sto.Copy("reports/source.txt", "archive/copy.txt")` issues one `CopyObject`
request in the same bucket. Relative keys use the configured work directory.
A leading slash selects a key from the bucket root. S3 limits a single copy to
sources of up to 5 GiB.

## Multipart uploads

Start with `sto.CreateMultipart(path)`. It accepts `ps.WithContentType` and
`minio.WithStorageClass`. Use `sto.WriteMultipart` with a zero-based index and
keep the returned parts for `sto.CompleteMultipart`. The adapter converts
indices to S3 part numbers, which start at one, and sorts the parts without
changing the caller's slice. Each part accepts `ps.WithContentMd5(...)` and
`ps.WithIoCallback(...)`. Every part except the last needs at least 5 MiB.
The server checks that rule only when the upload is completed. A rejected
completion keeps the upload open.

To recover an upload, pass `ps.WithMultipartID(id)` to `sto.Stat(path, ...)`
and call `sto.ListMultipart(obj)`. To discover pending uploads, use
`sto.List(key, ps.WithListMode(types.ListModePart))`. To abort, call
`sto.Delete(path, ps.WithMultipartID(id))`. Repeating the abort succeeds.
Omitting the upload ID targets the published object. Aborting keeps a published
object with the same key.

MinIO RELEASE.2025-10-15 lists pending uploads only for an exact object key.
A shorter prefix returns no uploads, although Amazon S3 accepts one. Abandoned
uploads stay on the server until they are aborted or expire under the server's
own cleanup settings.

## Limits

| Operation | Limit |
|-----------|-------|
| Write with `WithContentMd5`, `Copy` | 5 GiB |
| Multipart part (`WriteMultipart`) | 5 MiB to 5 GiB, except the last part |
| Max multipart parts | 10 000 |

`sto.Metadata()` reports the multipart limits. The
[integration tests](../../../services/minio/tests/) ran against a local MinIO
server built from RELEASE.2025-10-15T17-29-55Z.

## References

- [MinIO documentation](https://min.io/docs/minio/linux/index.html)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/minio)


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
