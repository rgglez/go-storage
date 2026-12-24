# azfile — Azure File Storage

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/azfile.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/azfile)
[![Status](https://img.shields.io/badge/status-beta-yellow)](../SERVICE-STATUS.md)

Backend for [Azure File Storage](https://azure.microsoft.com/en-us/products/storage/files/).

## Install

```bash
go get github.com/rgglez/go-storage/services/azfile
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/azfile"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

srv, err := azfile.NewServicer(
    ps.WithCredential("hmac:<account_name>:<account_key>"),
    ps.WithEndpoint("https://<account_name>.file.core.windows.net"),
    ps.WithWorkDir("/optional/dir/"),
)
if err != nil {
    return err
}
store, err := srv.Get("my-share")
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/azfile" // register azfile factory
)

store, err := services.NewStoragerFromString(
    "azfile://my-share/docs/?credential=hmac:ACCOUNT_NAME:ACCOUNT_KEY&endpoint=https://ACCOUNT_NAME.file.core.windows.net",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `azfile` | |
| name | `my-share` | File share name — placed right after `://` |
| work_dir | `/docs/` | Optional directory path |
| `credential` | `hmac:NAME:KEY` | Azure storage account name and key |
| `endpoint` | `https://ACCOUNT.file.core.windows.net` | Azure File service URL |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | Authentication. Format: `hmac:<account_name>:<account_key>` |
| `endpoint` | string | Yes | Azure File service URL. Format: `https://<account>.file.core.windows.net` |
| `name` | string | Storage only | File share name |
| `work_dir` | string | No | Working directory path. Defaults to `/` |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Servicer` | Yes | `Create`, `Delete`, `Get`, `List` |
| `Appender` | Yes | `CommitAppend`, `CreateAppend`, `WriteAppend` |
| `Direr` | Yes | `CreateDir` |

## Share management

`NewServicer` operates on shares in one storage account. `Create` creates
a share, `Get` checks that it exists, and `List` follows the service's
[continuation markers](https://learn.microsoft.com/en-us/rest/api/storageservices/list-shares).
Listing and opening shares through the service leave directories unchanged.
Writes create missing directories. You can also open a share directly
with `NewStorager`, which prepares a configured working directory.

**`srv.Delete(name)` deletes the entire share and its contents**, even
when a working directory was configured. The adapter omits the option to
[delete snapshots](https://learn.microsoft.com/en-us/rest/api/storageservices/delete-share).

## Resuming a listing

`sto.List("reports")` lists files and subdirectories directly under `reports/`.
Directory mode is now the default, so the path selects a directory. For a file
name prefix, use `sto.List("reports/inv", ps.WithListMode(types.ListModePrefix))`.
This lists files whose names start with `inv` in that directory only.

Both modes and `srv.List()` for shares support resumption. Save a nonempty
`it.ContinuationToken()` after processing a page and repeat the same call
with `ps.WithContinuationToken(token)`. Keep the share, working directory,
path and listing mode unchanged when listing files.

## Writing files

`Write` creates the file with its final size, replacing any previous contents,
and then uploads it in [ranges of up to 4 MiB](https://learn.microsoft.com/en-us/rest/api/storageservices/put-range).
It holds one range in memory at a time. If the write fails, the file keeps its
new size and the missing ranges read as zeros. Write it again before using it.

With `ps.WithContentMd5`, Azure checks the digest of content up to 4 MiB. For
larger content the adapter computes the digest itself and returns an error
before sending the last range if it does not match.

## Appending to files

Use one writer per file. `CreateAppend` creates a zero-length file,
replacing any previous contents. Each `WriteAppend` verifies the length
and ETag, [resizes the file](https://learn.microsoft.com/en-us/rest/api/storageservices/set-file-properties)
and [writes one range](https://learn.microsoft.com/en-us/rest/api/storageservices/put-range)
of up to 4 MiB. The adapter limits the total size to 1 TiB.
`CommitAppend` checks the final length and ETag and marks the handle readable.

These requests are separate. Readers can see a zero-filled tail between them,
and the version check cannot exclude a concurrent writer. If the range fails,
the adapter attempts to restore the previous length only when the resized
version still matches. Inspect the file before retrying an uncertain write.

## References

- [Azure File Storage documentation](https://azure.microsoft.com/en-us/products/storage/files/)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/azfile)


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
