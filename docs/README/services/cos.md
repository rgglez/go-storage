# cos — Tencent Cloud Object Storage

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/cos/v3.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/cos/v3)
[![Status](https://img.shields.io/badge/status-stable-brightgreen)](https://github.com/rgglez/go-storage)

Backend for [Tencent Cloud Object Storage (COS)](https://intl.cloud.tencent.com/product/cos).

## Install

```bash
go get github.com/rgglez/go-storage/services/cos/v3
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/cos/v3"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

// Create both Servicer and Storager
srv, sto, err := cos.New(
    ps.WithCredential("hmac:<secret_id>:<secret_key>"),
    ps.WithName("<bucket_name>"),
    ps.WithLocation("<region>"),   // e.g. "ap-beijing"
    ps.WithWorkDir("/optional/prefix/"),
)

// Create Storager only
sto, err := cos.NewStorager(
    ps.WithCredential("hmac:<secret_id>:<secret_key>"),
    ps.WithName("<bucket_name>"),
    ps.WithLocation("ap-beijing"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/cos/v3" // register cos factory
)

store, err := services.NewStoragerFromString(
    "cos://my-bucket-1250000000/prefix/?credential=hmac:SECRET_ID:SECRET_KEY&location=ap-beijing",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `cos` | |
| name | `my-bucket-1250000000` | Bucket name including appid suffix — placed right after `://` |
| work_dir | `/prefix/` | Optional key prefix |
| `credential` | `hmac:SECRET_ID:SECRET_KEY` | Tencent Cloud secret ID and key |
| `location` | `ap-beijing` | Required region (e.g. `ap-shanghai`, `na-ashburn`) |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | Authentication. Format: `hmac:<secret_id>:<secret_key>` |
| `name` | string | Yes | Bucket name (including appid suffix, e.g. `my-bucket-1250000000`) |
| `location` | string | Yes | Region (e.g. `ap-beijing`, `ap-shanghai`) |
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
| `Direr` | With `pairs.WithEnableVirtualDir()` | `CreateDir` |

Paths that start with `/` are taken from the bucket root; other paths are relative to `work_dir`.

## Resuming a listing

After processing the last entry on a page, save a nonempty
`it.ContinuationToken()`. Repeat the same call with the same path and
options and add `ps.WithContinuationToken(token)`.

For prefix and directory listings, COS returns the next marker after a complete
page. In `ListModePart` the token keeps the key and upload ID together, so a
second upload of the same key can appear on the next page. `ListMultipart`
resumes the parts of the same upload using the provider's part number. The SDK
returns buckets in one response.

## Server-side copy

`Copy` sends a single `PUT Object - Copy` request inside the same bucket and overwrites the destination. COS limits this request to objects of up to 5 GB and does not copy appendable objects. The SDK reads anything after `?` in the source key as a version ID, so `Copy` rejects such source keys with `services.ErrRestrictionDissatisfied` before sending a request.

```go
err := sto.Copy("reports/2024.csv", "archive/2024.csv")
```

## Appending

```go
o, err := sto.CreateAppend("logs/app.log", ps.WithContentType("text/plain"))
n, err := sto.WriteAppend(o, strings.NewReader("line 1\n"), 7)
n, err = sto.WriteAppend(o, strings.NewReader("line 2\n"), 7)
err = sto.CommitAppend(o)
```

- `CreateAppend` deletes any existing object at the path, because COS cannot append to a normal object. It does not create the new object yet.
- The first non-empty `WriteAppend` creates the appendable object and applies the content type. Each call sends the current offset as the `position`, and COS rejects it if another writer changed the object. `WithContentMd5` and `WithIoCallback` apply to each append.
- A zero-byte `WriteAppend` sends nothing. If nothing was appended, `CommitAppend` stores an empty normal object; otherwise it sends nothing.
- A reader that ends before `size` fails the request and leaves the offset unchanged.

Appendable objects cannot be copied and do not take part in versioning or lifecycle rules. Buckets with multi-AZ storage do not support appends. A later `Write` turns the object back into a normal one.

## Limits

| Operation | Limit |
|---|---|
| `Write`, `Copy` | 5 GB per request |
| `WriteAppend` | 5 GB for the whole appendable object |
| `WriteMultipart` | 10,000 parts, 1 MB to 5 GB each |

## Testing

The package tests run the shared `Appender` and `Copier` suites against an in-memory HTTP server that mimics the COS object API:

```bash
cd services/cos && go test -race .
```

The `tests/` suite needs a real bucket. Set `STORAGE_COS_INTEGRATION_TEST=on`, `STORAGE_COS_CREDENTIAL`, `STORAGE_COS_NAME` and `STORAGE_COS_LOCATION`.

## References

- [Tencent COS documentation](https://intl.cloud.tencent.com/document/product/436)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/cos/v3)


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
