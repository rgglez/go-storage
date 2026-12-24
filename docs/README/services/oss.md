# oss — Aliyun Object Storage Service

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/oss/v3.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/oss/v3)
[![Status](https://img.shields.io/badge/status-beta-yellow)](../SERVICE-STATUS.md)

Backend for [Alibaba Cloud Object Storage Service (OSS)](https://www.aliyun.com/product/oss).

## Install

```bash
go get github.com/rgglez/go-storage/services/oss/v3
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/oss/v3"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

// Create both Servicer and Storager
srv, sto, err := oss.New(
    ps.WithCredential("hmac:<access_key_id>:<access_key_secret>"),
    ps.WithEndpoint("https://oss-cn-hangzhou.aliyuncs.com"),
    ps.WithName("<bucket_name>"),
    ps.WithWorkDir("/optional/prefix/"),
)

// Create Storager only
sto, err := oss.NewStorager(
    ps.WithCredential("hmac:<access_key_id>:<access_key_secret>"),
    ps.WithEndpoint("https://oss-cn-hangzhou.aliyuncs.com"),
    ps.WithName("<bucket_name>"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/oss/v3" // register oss factory
)

// Static credentials
store, err := services.NewStoragerFromString(
    "oss://my-bucket/data/?credential=hmac:ACCESS_KEY_ID:ACCESS_KEY_SECRET&endpoint=https://oss-cn-hangzhou.aliyuncs.com",
)

// STS temporary credentials (reads ALIBABA_CLOUD_ACCESS_KEY_ID,
// ALIBABA_CLOUD_ACCESS_KEY_SECRET, ALIBABA_CLOUD_SECURITY_TOKEN from env)
store, err := services.NewStoragerFromString(
    "oss://my-bucket/?credential=env&endpoint=https://oss-cn-shanghai.aliyuncs.com",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `oss` | |
| name | `my-bucket` | Bucket name — placed right after `://` |
| work_dir | `/data/` | Optional key prefix |
| `credential` | `hmac:ID:SECRET` or `env` | Static HMAC keys or STS env-var credentials |
| `endpoint` | `https://oss-cn-hangzhou.aliyuncs.com` | OSS regional endpoint URL |
| `location` | `cn-hangzhou` | Region used to sign requests. Only needed for other endpoints |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | Authentication method. See [Credential formats](#credential-formats) below |
| `endpoint` | string | Yes | OSS endpoint URL (e.g. `https://oss-cn-hangzhou.aliyuncs.com`) |
| `location` | string | See below | Region used to sign requests, without the `oss-` prefix (e.g. `cn-hangzhou`). See [Signature version](#signature-version) |
| `name` | string | Yes | Bucket name |
| `work_dir` | string | No | Working directory (key prefix). Defaults to `/` |

### Signature version

The adapter signs with V4 when it knows the region. It reads the region from
regional endpoints such as `https://oss-us-west-1.aliyuncs.com`, including the
`-internal` ones. With any other endpoint, such as a custom domain, transfer
acceleration, dual-stack or finance cloud, set `location`:

```go
sto, err := oss.NewStorager(
    ps.WithCredential("hmac:<access_key_id>:<access_key_secret>"),
    ps.WithEndpoint("https://files.example.com"),
    ps.WithLocation("us-west-1"),
    ps.WithName("<bucket_name>"),
)
```

Without a region the adapter falls back to V1. Alibaba Cloud
[discontinued V1](https://www.alibabacloud.com/en/notice/notice_on_the_discontinuation_of_the_oss_v1_signature_algorithm_40f)
for new accounts and new buckets in 2025, so those requests fail with
`V1 signature is forbidden`. An explicit `location` takes precedence over the
endpoint and must match the region of the bucket.

V4 URLs are valid for seven days at most. Longer periods return
`services.ErrRestrictionDissatisfied`.

### Credential formats

| Format | Description |
|--------|-------------|
| `hmac:<access_key_id>:<access_key_secret>` | Static long-term credentials (RAM user or root account) |
| `env` | STS temporary credentials read from environment variables (see below) |

#### Static credentials (`hmac`)

```go
sto, err := oss.NewStorager(
    ps.WithCredential("hmac:<AccessKeyId>:<AccessKeySecret>"),
    ps.WithEndpoint("https://oss-cn-hangzhou.aliyuncs.com"),
    ps.WithName("<bucket_name>"),
)
```

#### STS temporary credentials (`env`)

When using Alibaba Cloud STS (Security Token Service), pass `"env"` as the credential value. The backend reads three environment variables:

| Variable | Description |
|----------|-------------|
| `ALIBABA_CLOUD_ACCESS_KEY_ID` | Temporary Access Key ID issued by STS |
| `ALIBABA_CLOUD_ACCESS_KEY_SECRET` | Temporary Access Key Secret issued by STS |
| `ALIBABA_CLOUD_SECURITY_TOKEN` | Security Token (required for STS) |

All three variables must be set; the backend returns an error if any is missing.

```bash
export ALIBABA_CLOUD_ACCESS_KEY_ID="STS.xxxxxxxx"
export ALIBABA_CLOUD_ACCESS_KEY_SECRET="yyyyyyyy"
export ALIBABA_CLOUD_SECURITY_TOKEN="CAISxxxxxxxxxxxxxxxx..."
```

```go
sto, err := oss.NewStorager(
    ps.WithCredential("env"),
    ps.WithEndpoint("https://oss-cn-hangzhou.aliyuncs.com"),
    ps.WithName("<bucket_name>"),
)
```

The security token is forwarded to the OSS SDK via `oss.SecurityToken(token)`. Refresh the environment variables and recreate the storager before the STS token expires.

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Servicer` | Yes | `Create`, `Delete`, `Get`, `List` |
| `Multiparter` | Yes | `CompleteMultipart`, `CreateMultipart`, `ListMultipart`, `WriteMultipart` |
| `Appender` | Yes | `CommitAppend`, `CreateAppend`, `WriteAppend` |
| `Direr` | With `pairs.WithEnableVirtualDir()` | `CreateDir` |
| `Linker` | Yes | `CreateLink` |
| `StorageHTTPSigner` | Yes | `QuerySignHTTPDelete`, `QuerySignHTTPRead`, `QuerySignHTTPWrite` |
| `MultipartHTTPSigner` | Yes | `QuerySignHTTPCompleteMultipart`, `QuerySignHTTPCreateMultipart`, `QuerySignHTTPListMultipart`, `QuerySignHTTPWriteMultipart` |

## Appending

`CreateAppend` deletes any existing object and stores an empty appendable one.
Each successful `WriteAppend` publishes its bytes and stores the
[next position](https://www.alibabacloud.com/help/en/oss/developer-reference/appendobject)
returned by OSS. OSS rejects an outdated position. `CommitAppend` sends no request. See the [append lifecycle](../ARCHITECTURE.md#35-append-lifecycle).

## Resuming a listing

After consuming a page, save a nonempty `it.ContinuationToken()`. Repeat the same
call with `ps.WithContinuationToken(token)`. This works for buckets, objects by
prefix or directory, pending multipart uploads and parts of a particular upload.
Keep the key and upload ID when resuming a part listing. The same token is also
accepted by `QuerySignHTTPListMultipart`.

A truncated object page containing only files can resume from its last key if a
compatible endpoint omits `NextMarker`. A truncated directory page containing
common prefixes needs the service marker. A missing marker in that case produces
an error matching `io.ErrNoProgress`.

## Signed requests

In addition to reads and writes, the adapter signs deletion and multipart
requests. Use a lifetime of at least one second for these operations.
The SDK encodes the expiration as a Unix timestamp in seconds.

1. Send the POST from `QuerySignHTTPCreateMultipart` and save the upload ID.
2. Use `sto.Create(key, ps.WithMultipartID(id))` to refer to the upload.
3. For each PUT from `QuerySignHTTPWriteMultipart`, attach exactly the declared
   bytes to `req.Body`. Preserve all headers, including `Content-MD5` when set.
4. Use `QuerySignHTTPListMultipart` to list the parts before completion.

OSS receives part number 1 for index 0. Initiation accepts `WithContentType`
and the OSS storage class. Send the XML body generated by
`QuerySignHTTPCompleteMultipart` unchanged, including the part ETags.

To abort, use `QuerySignHTTPDelete` with `ps.WithMultipartID(id)`. Omitting
that option deletes the published object. An empty ID is rejected.
Keep signed URLs private. [Local tests](../../../services/oss/signed_multipart_test.go)
sent the requests to an HTTP receiver with synthetic credentials.
[Provider verification](../CONTRIBUTING.md#checks-that-need-provider-access)
is still pending.

## References

- [Aliyun OSS documentation](https://www.alibabacloud.com/help/en/oss)
- [OSS endpoints list](https://www.alibabacloud.com/help/en/oss/user-guide/regions-and-endpoints)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/oss/v3)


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
