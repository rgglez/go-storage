# gdrive — Google Drive

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/gdrive.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/gdrive)
[![Status](https://img.shields.io/badge/status-stable-brightgreen)](https://github.com/rgglez/go-storage)

Backend for [Google Drive](https://www.google.com/drive/).

## Install

```bash
go get github.com/rgglez/go-storage/services/gdrive
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/gdrive"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

// Create Storager
sto, err := gdrive.NewStorager(
    ps.WithCredential("file:/path/to/credentials.json"),
    ps.WithWorkDir("/optional/folder/"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/gdrive" // register gdrive factory
)

store, err := services.NewStoragerFromString(
    "gdrive:///MyFolder/?credential=file:/path/to/credentials.json",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `gdrive` | |
| work_dir | `/MyFolder/` | Optional folder path in Google Drive |
| `credential` | `file:/path/credentials.json` | Path to OAuth2 credentials JSON file |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | Path to OAuth2 credentials JSON. Format: `file:<path>` |
| `work_dir` | string | No | Working directory path in Drive. Defaults to `/` |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Copier` | Yes | `Copy` |
| `Mover` | Yes | `Move` |
| `Direr` | Yes | `CreateDir` |

## Resuming a listing

`List` enumerates one directory. After processing the last file or folder on a
page, save the nonempty `it.ContinuationToken()`. Repeat the same directory
listing with `ps.WithContinuationToken(token)` to resume. The adapter follows
empty pages that carry a next-page token. Keep the directory and its contents
stable during the listing.

## Copying and moving files

`sto.Copy("reports/a.txt", "archive/b.txt")` creates a copy in the selected
folder. `sto.Move("archive/b.txt", "reports/c.txt")` keeps the source file ID
and [changes the parent folder](https://developers.google.com/workspace/drive/api/guides/folder)
when necessary. Relative paths use `work_dir`. A leading slash selects the
Drive root. The adapter creates missing destination folders. Both operations
reject directories and leave a file unchanged if both paths identify it.

Drive permits more than one item with the same name in a folder. The adapter
[looks up each path component](https://developers.google.com/workspace/drive/api/guides/search-files)
across all result pages and rejects ambiguous paths. It ignores trashed items.

Replacing a file is **not atomic**. Only after the transfer succeeds does the
adapter [move the old destination to the trash](https://developers.google.com/workspace/drive/api/guides/delete).
If that step fails, the transfer may have left two files with the same name.
The error includes the previous destination ID. Inspect the files by ID before
retrying, especially after a move.

## References

- [Google Drive API documentation](https://developers.google.com/drive/api)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/gdrive)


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
