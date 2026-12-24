# zip — ZIP archive files

[![Status](https://img.shields.io/badge/status-beta-yellow)](https://github.com/rgglez/go-storage)

Read-only access to a local ZIP archive through Go's `archive/zip` package.
The adapter indexes the central directory when opened and streams each member
independently. It never extracts files to disk.

## Try the local module

From `services/zip`, list an archive or write a single member to standard output.

```bash
go run ./examples/basic /path/to/archive.zip
go run ./examples/basic /path/to/archive.zip docs/hello.txt
go test -race ./...
```

The [module](../../../services/zip/go.mod) declares the import path
`github.com/rgglez/go-storage/v5/zip`. To use this checkout from a separate
test module, set `GO_STORAGE_ROOT` to its absolute path and run the following
in the test module.

```bash
go mod edit -require=github.com/rgglez/go-storage/v5/zip@v0.0.0 \
  -replace=github.com/rgglez/go-storage/v5/zip="$GO_STORAGE_ROOT/services/zip" \
  -replace=github.com/rgglez/go-storage/v5="$GO_STORAGE_ROOT"
```

## Usage

```go
import (
    "io"

    "github.com/rgglez/go-storage/v5/pairs"
    "github.com/rgglez/go-storage/v5/zip"
)

func preview(dst io.Writer) error {
    store, err := zip.NewStorager(
        pairs.WithName("/path/to/archive.zip"),
        pairs.WithWorkDir("/docs/"),
    )
    if err != nil {
        return err
    }
    defer store.(*zip.Storage).Close()
    _, err = store.Read("hello.txt", dst, pairs.WithOffset(1), pairs.WithSize(80))
    return err
}
```

## Connection string

Import the adapter to register the `zip` factory.

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    "github.com/rgglez/go-storage/v5/zip"
)

store, err := services.NewStoragerFromString("zip:///path/to/archive.zip/docs/")
if err != nil {
    return err
}
defer store.(*zip.Storage).Close()
```

The first `.zip/` separator, matched case-insensitively, ends the archive
filename. Use `WithName` and `WithWorkDir` separately if a parent directory
also ends in `.zip`.

## Configuration

| Pair | Type | Description |
|------|------|-------------|
| `name` | string | Local archive filename. Required unless `endpoint` is set. |
| `endpoint` | string | Optional `file:/path/to/archive.zip`. Takes precedence over `name`. |
| `work_dir` | string | Optional archive prefix. Defaults to `/`. |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Partial | `List`, `Metadata`, `Read`, `Stat` |

- `Metadata` returns the archive filename and working directory. `Stat` exposes
  the entry mode, uncompressed size and modification time for explicit members.
  Paths are relative to the selected prefix. Object IDs retain the full member name.
- `List` matches a prefix and returns explicit members in archive order.
  `pairs.WithListMode(types.ListModeDir)` lists immediate children, including
  inferred directories. Use `Stat("dir/")` to inspect an inferred directory.
- `Read` accepts a nonnegative offset and size. The callback receives only the
  bytes delivered to the writer. A range stops at the end of the member.
  Skipping bytes requires reading from the start of the member. Reads that
  reach EOF propagate checksum failures. A partial read cannot verify the
  entire member.
- Use regular files and directories with unique, relative, slash-separated
  names. Opening the archive checks all paths and rejects duplicates,
  encrypted entries and symbolic links within the selected prefix.
  Go supports Store and Deflate by default. Reading a member with an
  unsupported compression method returns `zip.ErrAlgorithm` from `archive/zip`.
- No write, delete or bucket operations are available. Close the archive
  after all readers finish.

## Resuming a listing

Save `it.ContinuationToken()` after processing a member or directory.
Repeat the same listing on the unchanged archive with the same working
directory, prefix and mode, adding `pairs.WithContinuationToken(token)`.
The iterator scans through the saved path again to reconstruct the set of
directories already returned. If the path is missing, `Next()` returns
`types.ErrInvalidContinuationToken`.

## References

- [Example](../../../services/zip/examples/basic/main.go)
- [Local tests](../../../services/zip/storage_test.go)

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
