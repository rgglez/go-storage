# storj — Storj Decentralized Cloud Storage

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/storj.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/storj)
[![Status](https://img.shields.io/badge/status-alpha-red)](https://github.com/rgglez/go-storage)

Backend for [Storj Decentralized Cloud Storage](https://www.storj.io/).

> **Alpha**: still under active development; API may change and some operations may not be implemented.

## Install

```bash
go get github.com/rgglez/go-storage/services/storj
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/storj"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

srv, err := storj.NewServicer(
    ps.WithCredential("apikey:<access_grant>"),
    ps.WithWorkDir("/optional/prefix/"),
)
if err != nil {
    return err
}
defer srv.(*storj.Service).Close()
store, err := srv.Get("my-bucket")
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/storj" // register storj factory
)

store, err := services.NewStoragerFromString(
    "storj://my-bucket/data/?credential=apikey:YOUR_ACCESS_GRANT",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `storj` | |
| name | `my-bucket` | Bucket name — placed right after `://` |
| work_dir | `/data/` | Optional key prefix |
| `credential` | `apikey:ACCESS_GRANT` | Serialized Storj access grant |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | Serialized Storj access grant. Format: `apikey:<access_grant>` |
| `name` | string | Storage only | Bucket name |
| `work_dir` | string | No | Working directory (key prefix). Defaults to `/` |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Servicer` | Yes | `Create`, `Delete`, `Get`, `List` |

## Resuming a listing

After processing a bucket or directory entry, save `it.ContinuationToken()`
and repeat the same `List` call with `ps.WithContinuationToken(token)`.
Uplink resumes after that bucket or child. The object cursor is relative to
the directory, including the trailing slash for a subdirectory. Preserve the
same prefix and access grant. The last item also has a cursor. The next
`Next()` returns `types.IterateDone` if there are no more entries.

## Bucket management

Use a serialized [access grant](https://storj.dev/learn/concepts/access/access-grants)
for the target project. The `apikey:` prefix selects the credential format
in go-storage. A bare API key or S3 gateway credentials cannot replace the grant.

`Create`, `Get`, `List` and `Delete` operate on buckets that the grant
allows you to manage. `Get` checks for an existing bucket. `Delete` uses
Uplink's empty-bucket operation and preserves the error for a non-empty bucket.
A working directory applies only to object operations.

Keep the service open until all handles returned by `Create`, `Get` and
`List` are finished. They share the service's Uplink project. A standalone
handle from `NewStorager` owns its project and should be closed with
`store.(*storj.Storage).Close()` when finished.

## Writing objects

`Write` rejects negative sizes and requires a reader for a positive size.
If the reader ends early, the adapter aborts the upload and returns an error
that matches `io.ErrUnexpectedEOF` with `errors.Is`. The previously published
object remains readable. The [local integration test](../../../services/storj/tests/storage_test.go)
checks this behavior on [TestPlanet over TCP](../../../ENTORNO-PRUEBAS.md#alternativa-local-con-testplanet-y-postgresql).

## References

- [Storj documentation](https://docs.storj.io/)
- [Storj access grants](https://storj.dev/learn/tutorials/quickstart-uplink-cli/uploading-your-first-object/create-first-access-grant)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/storj)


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
