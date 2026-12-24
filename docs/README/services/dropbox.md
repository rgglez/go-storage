# dropbox — Dropbox

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/dropbox/v3.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/dropbox/v3)
[![Status](https://img.shields.io/badge/status-stable-brightgreen)](https://github.com/rgglez/go-storage)

Backend for [Dropbox](https://www.dropbox.com/).

## Install

```bash
go get github.com/rgglez/go-storage/services/dropbox/v3
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/dropbox/v3"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

// Create Storager
sto, err := dropbox.NewStorager(
    ps.WithCredential("apikey:<access_token>"),
    ps.WithWorkDir("/optional/folder/"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/dropbox/v3" // register dropbox factory
)

store, err := services.NewStoragerFromString(
    "dropbox:///photos/?credential=apikey:YOUR_ACCESS_TOKEN",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `dropbox` | |
| work_dir | `/photos/` | Optional folder path inside Dropbox |
| `credential` | `apikey:ACCESS_TOKEN` | Dropbox OAuth2 access token |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | OAuth2 access token. Format: `apikey:<access_token>` |
| `work_dir` | string | No | Working directory path inside Dropbox. Defaults to `/` |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Appender` | Yes | `CommitAppend`, `CreateAppend`, `WriteAppend` |
| `Copier` | Yes | `Copy` |
| `Mover` | Yes | `Move` |
| `Direr` | Yes | `CreateDir` |

## Resuming a listing

`List` reads one folder by default. Pass `ps.WithListMode(types.ListModePrefix)`
to include descendants. A recursive response can also include the requested
folder itself. After processing the last entry on a page, save a nonempty
`it.ContinuationToken()`. Repeat the same call with the same folder
and mode and add `ps.WithContinuationToken(token)`. Dropbox resumes using the
cursor from the original folder listing. The adapter exposes it only while
`has_more` is true. The final cursor used for tracking later changes stays
private.

## Copying and moving files

`sto.Copy("reports/a.txt", "reports/b.txt")` keeps the source.
`sto.Move("reports/b.txt", "archive/b.txt")` moves the file on Dropbox.
Relative paths use `work_dir`. A leading slash selects the root visible to
the app. Both operations reject folders and leave a file unchanged when
both paths resolve to the same Dropbox ID, including case-only changes.

The adapter uses [Dropbox relocation requests](https://github.com/dropbox/dropbox-api-spec/blob/main/files.stone)
with automatic renaming disabled. Replacing an existing file takes several
requests and is **not atomic**. The adapter moves the previous destination
to a temporary sibling named `.go-storage-<uuid>`, then copies or moves
the source. On success it deletes the backup using its revision. On failure
it attempts to restore the previous file. Recovery can take up to 30 seconds
after cancellation. If recovery or cleanup fails, check the temporary path
in the error and inspect both files before retrying.

## Getting a Dropbox Access Token

1. Go to [Dropbox App Console](https://www.dropbox.com/developers/apps).
2. For integration tests, choose **App folder** to restrict the app to its own folder.
3. Under **Permissions**, enable `files.metadata.read`, `files.content.read` and
   `files.content.write`, then submit the changes.
4. Under **Settings → OAuth 2**, generate an access token for your account.

See the [Dropbox OAuth guide](https://developers.dropbox.com/oauth-guide) and
the [integration test instructions](../../../services/dropbox/tests/README.md).
Keep the token outside the repository.

## References

- [Dropbox API v2 documentation](https://www.dropbox.com/developers/documentation/http/documentation)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/dropbox/v3)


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
