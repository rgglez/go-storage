# azblob — Azure Blob Storage

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/azblob/v3.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/azblob/v3)
[![Status](https://img.shields.io/badge/status-stable-brightgreen)](https://github.com/rgglez/go-storage)

Backend for [Azure Blob Storage](https://docs.microsoft.com/en-us/azure/storage/blobs/storage-blobs-introduction).

## Install

```bash
go get github.com/rgglez/go-storage/services/azblob/v3
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/azblob/v3"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

// Create both Servicer and Storager
srv, sto, err := azblob.New(
    ps.WithCredential("hmac:<account_name>:<account_key>"),
    ps.WithEndpoint("https://<account_name>.blob.core.windows.net"),
    ps.WithName("<container_name>"),
    ps.WithWorkDir("/optional/prefix/"),
)

// Create Storager only
sto, err := azblob.NewStorager(
    ps.WithCredential("hmac:<account_name>:<account_key>"),
    ps.WithEndpoint("https://<account_name>.blob.core.windows.net"),
    ps.WithName("<container_name>"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/azblob/v3" // register azblob factory
)

store, err := services.NewStoragerFromString(
    "azblob://my-container/prefix/?credential=hmac:ACCOUNT_NAME:ACCOUNT_KEY&endpoint=https://ACCOUNT_NAME.blob.core.windows.net",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `azblob` | |
| name | `my-container` | Container name — placed right after `://` |
| work_dir | `/prefix/` | Optional key prefix |
| `credential` | `hmac:NAME:KEY` | Azure storage account name and key |
| `endpoint` | `https://ACCOUNT.blob.core.windows.net` | Azure Blob service URL |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | Authentication. Format: `hmac:<account_name>:<account_key>` |
| `endpoint` | string | Yes | Azure Blob service URL. Format: `https://<account>.blob.core.windows.net` |
| `name` | string | Yes | Container name |
| `work_dir` | string | No | Working directory (key prefix). Defaults to `/` |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Servicer` | Yes | `Create`, `Delete`, `Get`, `List` |
| `Multiparter` | Yes | `CompleteMultipart`, `CreateMultipart`, `ListMultipart`, `WriteMultipart` |
| `Appender` | Yes | `CommitAppend`, `CreateAppend`, `WriteAppend` |
| `Blocker` | Yes | `CombineBlock`, `CreateBlock`, `ListBlock`, `WriteBlock` |
| `Pager` | Yes | `CreatePage`, `WritePage` |
| `Copier` | Yes | `Copy` |
| `Direr` | With `pairs.WithEnableVirtualDir()` | `CreateDir` |

## Storage Classes

| Constant | Azure Tier | Description |
|----------|-----------|-------------|
| `azblob.StorageClassArchive` | Archive | Lowest cost, highest latency |
| `azblob.StorageClassCool` | Cool | Infrequent access |
| `azblob.StorageClassHot` | Hot | Frequent access |
| `azblob.StorageClassNone` | (default) | No tier specified |

```go
import "github.com/rgglez/go-storage/services/azblob/v3"

n, err := sto.Write("path/to/blob", r, size,
    azblob.WithAccessTier(string(azblob.StorageClassCool)),
)
```

`Write`, `CreateDir`, `Copy`, `CombineBlock` and `CompleteMultipart` accept `WithAccessTier`.

## Server-Side Encryption

Customer-provided key (AES-256):

```go
n, err := sto.Write("path", r, size,
    azblob.WithEncryptionKey([]byte{...32 bytes...}),
    azblob.WithEncryptionScope("my-scope"),
)
```

The adapter always sends the `AES256` algorithm. It applies the scope only together
with a key. `Read`, `Write`, `Stat`, `CreateAppend` and `WriteAppend` accept both
pairs. The copy, multipart, block and page operations do not accept these pairs.

## Server-side copy

`sto.Copy("reports/source.txt", "archive/copy.txt")` starts a copy inside the same
container and waits until Azure reports success. Relative keys use the configured
work directory. A leading slash selects a key from the container root. The
destination can already exist. Azure copies the content type and metadata.
Pass `azblob.WithAccessTier(...)` to set the destination tier.

Cancelling the context stops the wait, but the adapter does not abort the copy.
The service can still complete it afterwards. A copy that ends in any state other
than `success` returns an error.

## Appending

`CreateAppend` stores an empty append blob, replacing any existing blob. Each
`WriteAppend` commits one block with
[Append Block](https://learn.microsoft.com/en-us/rest/api/storageservices/append-block)
and advances the offset. `CommitAppend` sends no request and does not seal the blob. See the [append lifecycle](../ARCHITECTURE.md#35-append-lifecycle).

## Resuming a listing

Container listings and all three object listing modes (prefix, directory and
pending uploads) accept `ps.WithContinuationToken(token)`. Save a nonempty
`it.ContinuationToken()` after processing the last item on a page and reuse it
with the same account, container, path and mode as applicable. Filtering staging
blobs can produce an empty intermediate page, which the iterator skips.

`ListBlock` and `ListMultipart` use a single block-list response for the blob.

## Block blobs

Call `sto.CreateBlock(path)` to open a local handle. This leaves any published
content intact. Use `sto.WriteBlock(obj, reader, size, id)` to stage a block.
Pass the original ID as a string of 1 to 64 bytes. Use the same byte length
for every ID on a blob. The adapter handles [Base64 encoding](https://learn.microsoft.com/en-us/rest/api/storageservices/put-block).

`sto.ListBlock(obj)` returns an iterator over the IDs and sizes available for
publication, sorted by ID. When both a committed and a staged version exist,
the staged version wins. If the blob does not exist and no blocks have been
staged, the iterator is empty. Use `CreateBlock` to reopen a staging handle
or `Stat` to open a published block blob. All writers to a key share the same
staged blocks. For independent sessions, use [multipart uploads](#multipart-uploads).

`sto.CombineBlock(obj, []string{"02", "01", "02"})` publishes the selected
blocks in that order. Repeating an ID repeats its bytes. Azure's
[Put Block List](https://learn.microsoft.com/en-us/rest/api/storageservices/put-block-list)
discards unselected blocks. Supply `ps.WithContentType` and
`azblob.WithAccessTier` at publication time if needed. Call `Stat` for fresh
metadata after publishing.

## Page blobs

`sto.CreatePage(path, ps.WithSize(4096))` creates a zero-filled 4 KiB page
blob. **Creating it again replaces its contents.** Pass `ps.WithContentType`
at creation time. To update an existing page blob, retrieve its handle with
`sto.Stat(path)` and check `obj.Mode.IsPage()`.

`sto.WritePage(obj, reader, 1024, 2048)` updates bytes 2048 through 3071.
The size and offset must be multiples of 512 bytes and fit within the
[allocated capacity](https://learn.microsoft.com/en-us/rest/api/storageservices/put-blob).
A [page update](https://learn.microsoft.com/en-us/rest/api/storageservices/put-page)
is immediately readable. Use `Read` with `ps.WithOffset` and `ps.WithSize` to
retrieve any byte range.

Both `WritePage` and `WriteBlock` accept `ps.WithIoCallback` and
`ps.WithContentMd5` (Base64). They prepare exactly the requested byte count
before sending the request. A short reader fails with `io.ErrUnexpectedEOF`.
Blocks over 8 MiB require temporary disk space on the client.

## Multipart uploads

Start with `sto.CreateMultipart(path)`. Pass `ps.WithContentType(...)` there,
because the published blob keeps that type. Use `sto.WriteMultipart` with a
zero-based index and keep the returned parts for `sto.CompleteMultipart`. Each
part accepts `ps.WithContentMd5(...)` and `ps.WithIoCallback(...)`. Writing the
same index again replaces that part. The parts can be passed in any order. The
adapter rejects duplicate indices and parts from another upload.
`Part.ETag` holds the Azure block ID. It is not a content hash.

Azure associates blocks with a blob, not with an upload ID. Each upload therefore
uses a temporary block blob at the container root:
`.go-storage-multipart-v1/<base64url(key)>.<upload ID>`. `CompleteMultipart`
commits the blocks to that blob. It then copies the blob to the destination and
deletes the temporary blob. The destination changes only on completion. Aborting an
upload keeps the published blob with the same key. `WithAccessTier` on
`CompleteMultipart` sets the tier of the published blob.

To recover an upload, pass `ps.WithMultipartID(id)` to `sto.Stat(path, ...)`
and call `sto.ListMultipart(obj)`. To discover pending uploads, use
`sto.List(prefix, ps.WithListMode(types.ListModePart))`. To abort, call
`sto.Delete(path, ps.WithMultipartID(id))`. Repeating the abort succeeds.
Omitting the upload ID targets the published blob.

Take the following into account:

- The credential needs write and delete access at the container root, even when
  a work directory is configured. Regular listings hide the temporary prefix.
  Other tools see it.
- Abandoned uploads stay until someone aborts them. Azure removes uncommitted
  blocks after seven days, but the empty temporary blob remains. A lifecycle rule
  on the `.go-storage-multipart-v1/` prefix can delete old sessions.
- Completion stores the data twice until the temporary blob is deleted. Large
  uploads also wait for the server-side copy. Cancelling the context during that
  wait has the same effect as in `Copy`.
- If the blob is published but the cleanup fails, `CompleteMultipart` returns an
  error and the object is already in `ModeRead`. Abort the upload ID to remove the
  temporary blob.
- The temporary name grows with the key. Keys of up to 721 bytes in UTF-8,
  including the work directory, fit in Azure's 1,024-character limit.

## Limits

| Operation | Limit |
|-----------|-------|
| Single write (`Write`) | 5 000 MB |
| Single append chunk (`WriteAppend`) | 4 MB |
| Max append operations | 50 000 |
| Block ID length | 1 to 64 bytes before encoding |
| Block size (`WriteBlock`) | 0 to 2 147 483 647 bytes |
| IDs per `CombineBlock` | 1 to 50 000, including repeated IDs |
| Page blob capacity (`CreatePage`) | 512 bytes to 8 TiB, in multiples of 512 |
| Page update (`WritePage`) | 512 bytes to 4 MiB, in multiples of 512 |
| Multipart part (`WriteMultipart`) | 0 to 2 147 483 647 bytes |
| Max multipart parts | 50 000 |
| Multipart key length | 721 bytes in UTF-8 |

Azure accepts blocks of up to 4 000 MiB. The pinned SDK decodes block sizes
into signed 32-bit integers, which limits both native blocks and multipart parts. `sto.Metadata()` reports
these multipart limits.

The [integration tests](../../../services/azblob/tests/) ran against Azurite 3.35.0.
The [block and page tests](../../../services/azblob/tests/transfer_test.go)
cover publication, listing, replacement, sparse writes and range reads.
Azurite also accepted a 4 MiB page update, an empty block and an 8 MiB + 1 byte
block prepared on disk. These cases, empty multipart parts and empty uploads
still need confirmation on Azure. Use a test account to verify authentication,
customer-provided keys, tiers, lifecycle rules and service limits.

## References

- [Azure Blob Storage documentation](https://docs.microsoft.com/en-us/azure/storage/blobs/)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/azblob/v3)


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
