# us3 — UCloud Object Storage

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/us3.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/us3)
[![Status](https://img.shields.io/badge/status-beta-yellow)](https://github.com/rgglez/go-storage)

Backend for [UCloud US3 (formerly UFile) Object Storage](https://www.ucloud.cn/site/product/ufile.html).

The adapter manages private buckets through the [UCloud management API](https://www.ucloud-global.com/en/docs/api/ufile-api).
For objects and multipart uploads it uses the [US3 S3 interface](https://www.ucloud-global.com/en/docs/ufile/devguide/s3/s3_introduction)
with path-style requests and Signature Version 4. The constructors validate configuration locally.
The first operation checks the credentials against the corresponding endpoint.

## Install

```bash
go get github.com/rgglez/go-storage/services/us3
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/us3"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

srv, sto, err := us3.New(
    ps.WithCredential("hmac:<public_key>:<private_key>"),
    ps.WithEndpoint("https://s3-cn-bj.ufileos.com"),
    ps.WithName("my-bucket"),
    ps.WithWorkDir("/data/"),
)
if err != nil {
    return err
}
```

Use `NewStorager` for an existing bucket or `NewServicer` for bucket management.
Only `New` and `NewStorager` need the bucket name at initialization.

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/us3" // register us3 factory
)

store, err := services.NewStoragerFromString(
    "us3://my-bucket/data/?credential=hmac:PUBLIC_KEY:PRIVATE_KEY&endpoint=https://cn-bj.ufileos.com",
)
```

Percent-encode query values that contain reserved characters. Keep credentials and connection strings out of logs.

## Configuration

| Pair | Description |
|------|-------------|
| `credential` | Required. Use `hmac:PUBLIC_KEY:PRIVATE_KEY`. Object operations accept a US3 token key pair or API keys. Bucket management requires authorized UCloud API keys. |
| `endpoint` | Required. Use a regional public HTTPS endpoint such as `https://s3-cn-bj.ufileos.com`. The adapter also accepts `https://cn-bj.ufileos.com` and converts it to the S3 endpoint for object requests. |
| `location` | Inferred from the regional host. If set, it must match the region. Loopback addresses require an explicit location, such as `us-east-1` for local MinIO. |
| `project` | Use `us3.WithProject("org-...")` for a specific project. Omit it for the default project. Subaccounts should specify the project ID. |
| `name` | Bucket name of 3 to 63 lowercase letters, digits or hyphens, starting and ending with a letter or digit. |
| `work_dir` | Prefix for relative keys. Defaults to `/`. Absolute paths start at the bucket root. |

## Bucket management

`Create` requests a private bucket. `Get` and `List` use regional `DescribeBucket` requests.
`Delete` acts on the entire bucket, regardless of the working prefix. Empty it first.
UCloud can reject deletion during the first 20 minutes after creation (code 15014)
or while the bucket still contains objects (15023). See the [US3 error codes](https://docs.ucloud.cn/api/ufile-api/error_code).
For regional endpoints, management requests go to `https://api.ucloud.cn/`.
For loopback tests both APIs use the supplied local address. MinIO only exercises the object API.

## Objects and multipart uploads

- `Create` builds a local reference. `Write` accepts up to 1 GiB and prepares the declared number of bytes before sending a PUT. Inputs over 8 MiB require temporary disk space. A short source fails before the destination changes.
- `Read` supports byte ranges. `Stat` returns the available HTTP metadata. Treat ETags as opaque values. US3 does not support S3 MD5 verification.
- `List` follows pages internally. Use prefix mode for all matching keys, directory mode for immediate children or `types.ListModePart` for pending uploads.
- Save the key and upload ID from `CreateMultipart`. Part indices start at zero. The adapter accepts at most 10,000 parts of 8 MiB each. Only the last part may be shorter. Supply the parts with their original ETags and sizes to `CompleteMultipart`.
- Resume with `Stat(key, pairs.WithMultipartID(id))` and `ListMultipart`. Cancel with `Delete(key, pairs.WithMultipartID(id))`. Omitting the ID deletes the published object instead.

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Servicer` | Yes | `Create`, `Delete`, `Get`, `List` |
| `Multiparter` | Yes | `CompleteMultipart`, `CreateMultipart`, `ListMultipart`, `WriteMultipart` |

## Resuming a listing

After processing the last entry on a page, save a nonempty
`it.ContinuationToken()`. Repeat the same call with the same path and
options and add `ps.WithContinuationToken(token)`.

Prefix and directory listings resume with the token from `ListObjectsV2`.
`ListModePart` preserves both the key and upload ID. For `ListMultipart`,
repeat the request for the same upload.

`Servicer.List` uses an offset after each full page of 20 buckets. Keep the
region, project and bucket order stable. If the last page was full, the next
request can return no buckets.

## Integration tests

The [local tests](../../../services/us3/service_test.go) simulate the management API,
including bucket creation and deletion. The [integration tests](../../../services/us3/tests/storage_test.go)
require an existing disposable bucket. Set `STORAGE_US3_ENDPOINT`, `STORAGE_US3_NAME`
and `STORAGE_US3_CREDENTIAL` privately. Set `STORAGE_US3_LOCATION` and `STORAGE_US3_PROJECT` as needed.

From `services/us3`, run each check separately with the appropriate credentials.

```bash
STORAGE_US3_SERVICE_TEST=on go test -mod=readonly -race -count=1 -v -run '^TestBucketLookup$' ./tests
STORAGE_US3_INTEGRATION_TEST=on go test -mod=readonly -race -count=1 -v -run '^Test(Storager|Multiparter|MultipartRoundTrip|FailedCommit|ResumeListing)$' ./tests
```

The first command only reads bucket information. The second writes and deletes test objects
under random `audit-` prefixes and intentionally tries an incorrect part ETag.
`TestResumeListing` creates and removes 201 empty objects.
Check for leftover objects and unfinished uploads after interruptions.
Requests, storage and transfers can incur charges. See the [local MinIO results](../../../ENTORNO-PRUEBAS.md#2026-12-21--f54--us3).

## References

- [UCloud US3 documentation](https://docs.ucloud.cn/ufile/README)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/us3)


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
