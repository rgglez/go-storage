# gcs — Google Cloud Storage

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/gcs/v3.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/gcs/v3)
[![Status](https://img.shields.io/badge/status-stable-brightgreen)](https://github.com/rgglez/go-storage)

Backend for [Google Cloud Storage (GCS)](https://cloud.google.com/storage/).

## Install

```bash
go get github.com/rgglez/go-storage/services/gcs/v3
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/gcs/v3"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

// Using a service account key file
srv, sto, err := gcs.New(
    ps.WithCredential("file:/path/to/service-account.json"),
    ps.WithName("<bucket_name>"),
    ps.WithProjectID("my-gcp-project"),
    ps.WithWorkDir("/optional/prefix/"),
)

// Using a base64-encoded service account key
srv, sto, err := gcs.New(
    ps.WithCredential("base64:<base64-encoded-json>"),
    ps.WithName("<bucket_name>"),
    ps.WithProjectID("my-gcp-project"),
)

// Using Application Default Credentials (ADC)
srv, sto, err := gcs.New(
    ps.WithCredential("env"),
    ps.WithName("<bucket_name>"),
    ps.WithProjectID("my-gcp-project"),
)

// Create Storager only
sto, err := gcs.NewStorager(
    ps.WithCredential("env"),
    ps.WithName("<bucket_name>"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/gcs/v3" // register gcs factory
)

// Using a service account key file
store, err := services.NewStoragerFromString(
    "gcs://my-bucket/data/?credential=file:/path/to/service-account.json",
)

// Using Application Default Credentials
store, err := services.NewStoragerFromString(
    "gcs://my-bucket/?credential=env",
)

// Servicer (bucket management) — requires project_id
store, err := services.NewStoragerFromString(
    "gcs://my-bucket/?credential=env&project_id=my-gcp-project",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `gcs` | |
| name | `my-bucket` | Bucket name — placed right after `://` |
| work_dir | `/data/` | Optional key prefix |
| `credential` | `file:/path/key.json`, `base64:...`, `env` | See [Credential formats](#credential-formats) |
| `project_id` | `my-gcp-project` | Required only when using `NewServicerFromString` |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | Auth method: `file:<path>`, `base64:<json>`, or `env` |
| `name` | string | Yes | Bucket name |
| `project_id` | string | Yes (Servicer) | GCP project ID |
| `work_dir` | string | No | Working directory (key prefix). Defaults to `/` |

### Credential formats

| Format | Description |
|--------|-------------|
| `file:/path/to/key.json` | Path to a service account JSON key file |
| `base64:<encoded>` | Base64-encoded service account JSON |
| `env` | Application Default Credentials (reads `GOOGLE_APPLICATION_CREDENTIALS`, well-known files, or metadata server) |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Servicer` | Yes | `Create`, `Delete`, `Get`, `List` |
| `Multiparter` | Yes | `CompleteMultipart`, `CreateMultipart`, `ListMultipart`, `WriteMultipart` |
| `Copier` | Yes | `Copy` |
| `Direr` | With `pairs.WithEnableVirtualDir()` | `CreateDir` |

## Resuming a listing

Save a nonempty `ContinuationToken()` after processing the last visible item
on a page. Repeat the same call with `ps.WithContinuationToken(token)` to
resume. This works for buckets, objects by prefix or directory, pending uploads
and the parts of a particular upload. Keep the same project, bucket, working
directory, path, mode and upload ID as applicable.

GCS determines the page size. The adapter drains the SDK buffer before exposing
a token, even when it contains more than 200 entries. Temporary objects and
intermediate compose results can leave a page with no visible entries. The
iterator follows the next token automatically in that case.

## Storage Classes

| Constant | GCS Class |
|----------|-----------|
| `gcs.StorageClassStandard` | STANDARD |
| `gcs.StorageClassNearLine` | NEARLINE |
| `gcs.StorageClassColdLine` | COLDLINE |
| `gcs.StorageClassArchive` | ARCHIVE |

```go
n, err := sto.Write("path/to/object", r, size,
    gcs.WithStorageClass(gcs.StorageClassNearLine),
)
```

## Server-Side Encryption

Customer-supplied encryption key (CSEK):

```go
n, err := sto.Write("path", r, size,
    gcs.WithEncryptionKey([]byte{...32 bytes...}),
)
```

`Read` also accepts `WithEncryptionKey`. Use `gcs.WithKmsKeyName(...)` in `Write`
for a Cloud KMS key. `Copy` and the multipart operations accept neither pair.

## Writing objects

`Write` sends exactly `size` bytes. If the reader ends early, the adapter cancels
the upload and returns an error, so no truncated object is published.
`ps.WithContentMd5` takes the base64 MD5 digest, as in the other services.
Google Cloud Storage rejects the upload if the content does not match.

## Server-side copy

`sto.Copy("reports/source.txt", "archive/copy.txt")` copies an object inside the
same bucket with the rewrite API. The SDK repeats the request until the copy is
complete. Relative keys use the configured work directory. A leading slash
selects a key from the bucket root. The destination can already exist. The service
copies the content type and metadata. Cancelling the context stops the copy
before the destination is written. Sources encrypted with a customer-supplied key
are not supported.

## Multipart uploads

The pinned SDK has no multipart upload sessions. The adapter builds them from
temporary objects and the compose API. Start with `sto.CreateMultipart(path)`.
Pass `ps.WithContentType(...)` there, because the published object keeps that
type. The type defaults to `application/octet-stream`. Use `sto.WriteMultipart`
with a zero-based index and keep the returned parts for `sto.CompleteMultipart`.
Each part accepts `ps.WithContentMd5(...)` and `ps.WithIoCallback(...)`. Writing
the same index again replaces that part. The parts can be passed in any order.
`Part.ETag` holds the generation of the part object. It is not a content hash.

Each upload uses objects at the bucket root:

- `.go-storage-multipart-v1/<base64url(key)>.<upload ID>` marks the upload.
- `.../<upload ID>/00000` to `.../<upload ID>/09999` hold the parts.

`CompleteMultipart` compares every part with the current listing. It rejects
duplicate indices, parts from another upload and parts replaced after they were
written. It then composes the parts into the destination with their generations
pinned. Compose accepts 32 sources per request, so more parts need intermediate
objects. The destination changes only with the last request. Finally, the adapter
deletes the temporary objects. Aborting an upload keeps the published object with
the same key.

To recover an upload, pass `ps.WithMultipartID(id)` to `sto.Stat(path, ...)`
and call `sto.ListMultipart(obj)`. To discover pending uploads, use
`sto.List(prefix, ps.WithListMode(types.ListModePart))`. To abort, call
`sto.Delete(path, ps.WithMultipartID(id))`. Repeating the abort succeeds.
Omitting the upload ID targets the published object.

Take the following into account:

- The credential needs to create, list and delete objects at the bucket root,
  even when a work directory is configured. Regular listings hide the temporary
  prefix. Other tools see it.
- Abandoned uploads stay until someone aborts them. A lifecycle rule on the
  `.go-storage-multipart-v1/` prefix can delete old sessions.
- Parts take the bucket's default storage class. Compose requires one class for
  all sources, and the published object keeps it. In Nearline, Coldline and Archive
  buckets, deleting the parts can incur early deletion fees. With soft delete or
  Object Versioning, the deleted parts can stay billable.
- Composite objects have a CRC32C checksum but no MD5 hash.
- If the object is published but the cleanup fails, `CompleteMultipart` returns an
  error and the object is already in `ModeRead`. Abort the upload ID to remove the
  temporary objects.
- Customer-supplied encryption keys are not supported, because compose sources
  cannot use them.
- The temporary names grow with the key. Keys of up to 714 bytes in UTF-8,
  including the work directory, fit in the 1,024-byte object name limit.

## Limits

| Operation | Limit |
|-----------|-------|
| Multipart part (`WriteMultipart`) | 0 bytes to 5 TiB |
| Max multipart parts | 10 000 |
| Multipart key length | 714 bytes in UTF-8 |

`sto.Metadata()` reports these multipart limits.

## Testing

The [integration tests](../../../services/gcs/tests/) ran against fake-gcs-server 1.52.3.
That emulator does not verify MD5 hashes or the generation of compose sources. It
also returns no page token when it truncates a listing, and it keeps the previous
content type when a compose replaces an object. The
[package tests](../../../services/gcs/transfer_test.go) check the MD5 value sent and
the [pagination tests](../../../services/gcs/continuation_test.go) check resumption
against a local HTTP server. Authentication, storage classes,
lifecycle rules and compose behaviour still require verification against a test
project.

## References

- [Google Cloud Storage documentation](https://cloud.google.com/storage/docs)
- [Application Default Credentials](https://cloud.google.com/docs/authentication/application-default-credentials)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/gcs/v3)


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
