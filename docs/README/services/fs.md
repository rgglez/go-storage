# fs — Local File System

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/fs/v4.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/fs/v4)
[![Status](https://img.shields.io/badge/status-stable-brightgreen)](https://github.com/rgglez/go-storage)

Backend for the local file system. Supports cross-platform operation (Linux, macOS, Windows).

## Install

```bash
go get github.com/rgglez/go-storage/services/fs/v4
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/fs/v4"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

// Create Storager (no Servicer for fs)
sto, err := fs.NewStorager(
    ps.WithWorkDir("/path/to/work/dir"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/fs/v4" // register fs factory
)

// Root of the filesystem
store, err := services.NewStoragerFromString("fs:///")

// Specific working directory
store, err := services.NewStoragerFromString("fs:///tmp/myapp")
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `fs` | |
| work_dir | `/tmp/myapp` | Absolute path used as the root for all operations; defaults to `/` |

No credential, endpoint, or name required.

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `work_dir` | string | No | Base directory for all operations. Created automatically if absent. Defaults to `/` |

No credential or endpoint required — the local filesystem is used directly.

## Special Paths

The `fs` backend recognizes these special paths regardless of `work_dir`:

| Path | Description |
|------|-------------|
| `/dev/stdin` | Standard input |
| `/dev/stdout` | Standard output |
| `/dev/stderr` | Standard error |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Appender` | Yes | `CommitAppend`, `CreateAppend`, `WriteAppend` |
| `Copier` | Yes | `Copy` |
| `Mover` | Yes | `Move` |
| `Direr` | Yes | `CreateDir` |
| `Linker` | Yes | `CreateLink` |
| `Fetcher` | Yes | `Fetch` |

## Example: Copy a local file

```go
import (
    "bytes"

    "github.com/rgglez/go-storage/services/fs/v4"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

func copyFile() error {
    sto, err := fs.NewStorager(ps.WithWorkDir("/tmp"))
    if err != nil {
        return err
    }

    // Read the content into memory and write it to another file.
    var buf bytes.Buffer
    size, err := sto.Read("input.txt", &buf)
    if err != nil {
        return err
    }
    if _, err = sto.Write("output.txt", &buf, size); err != nil {
        return err
    }

    // Copy the file directly.
    if err = sto.Copy("input.txt", "copy.txt"); err != nil {
        return err
    }

    _, err = sto.CreateDir("subdir")
    return err
}
```

## Notes

- The `work_dir` is evaluated through symlinks on creation.
- `Stat` uses `Lstat` internally (does **not** follow symlinks).
- Each successful `WriteAppend` is readable at once and advances the append offset, including after a short read from the source. `CommitAppend` does nothing and does not call `fsync`.
- Files are created with mode `0664`; directories with `0755`.

## References

- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/fs/v4)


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
