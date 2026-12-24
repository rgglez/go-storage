# cephfs — Ceph Filesystem

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/cephfs.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/cephfs)
[![Status](https://img.shields.io/badge/status-beta-yellow)](https://github.com/rgglez/go-storage)

This adapter opens an existing directory on a Linux kernel mount of
[CephFS](https://docs.ceph.com/en/latest/cephfs/). The host manages the
monitor addresses, CephX credentials and mount lifecycle. The Go package
does not link against libcephfs.

## Install

```bash
go get github.com/rgglez/go-storage/services/cephfs
```

Use a dedicated directory with appropriate CephX and POSIX permissions.
See the [MicroCeph lab](../../../ENTORNO-PRUEBAS.md#68-cephfs-mediante-microceph-en-una-máquina-virtual)
for a single-node setup.

## Usage

```go
import (
    "io"

    "github.com/rgglez/go-storage/services/cephfs"
    "github.com/rgglez/go-storage/v5/pairs"
)

func inspect() error {
    store, err := cephfs.NewStorager(pairs.WithWorkDir("/mnt/gostorage/tests"))
    if err != nil {
        return err
    }
    defer store.(io.Closer).Close()
    _, err = store.Stat(".")
    return err
}
```

## Connection String

With the provider registered by importing
`github.com/rgglez/go-storage/services/cephfs`, the equivalent call is
`services.NewStoragerFromString("cephfs:///mnt/gostorage/tests/")`.
Close each instance when finished. Closing releases its directory handle
and leaves the mount in place.

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `work_dir` | string | Yes | Clean absolute path to an existing directory on a kernel CephFS mount |

The constructor checks the opened directory with `fstatfs`. It rejects local
filesystems, FUSE mounts and nonempty `endpoint` or `credential` options.
Keep keys in the host's Ceph configuration. Use a trusted directory without
nested mounts or special devices. Operations use `os.Root` and accept relative
paths or absolute paths inside the working directory. Parent traversal is rejected.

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

- `Create` constructs a local handle. `Stat` reports file sizes, modification
  times and link targets. `Read` accepts byte offsets and size limits.
- `Write` and `Copy` publish a new file by renaming a temporary file in the
  destination directory. They replace the inode and its metadata. New files
  use mode 0600 and new directories use 0700, subject to the process umask.
  `Move` renames regular files. `Delete` is nonrecursive.
- `CreateLink` stores a relative symbolic link to a path in the working
  directory. It can replace a link or refer to a missing target.
- `List` reads the immediate children in name order into memory. Resume with
  the last returned path as `continuation_token` on an unchanged directory.
- `CreateAppend` resets a file. Use one writer per file. Each `WriteAppend`
  checks the expected length and advances the offset by the bytes written,
  including partial writes. `CommitAppend` syncs the file and ends the session.
- Context cancellation is checked between I/O operations. A blocked kernel
  call can outlive a deadline.

## Integration tests

From `services/cephfs`, choose an existing disposable directory on the mount.
The [suites](../../../services/cephfs/tests/storage_test.go) create and remove
their own temporary subdirectories.

```bash
STORAGE_CEPHFS_INTEGRATION_TEST=on STORAGE_CEPHFS_WORK_DIR=/mnt/gostorage/tests \
  go test -race -count=1 ./...
```

## References

- [Ceph documentation](https://docs.ceph.com/en/latest/cephfs/)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/cephfs)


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
