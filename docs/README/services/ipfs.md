# ipfs — InterPlanetary File System

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/ipfs.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/ipfs)
[![Status](https://img.shields.io/badge/status-stable-brightgreen)](https://github.com/rgglez/go-storage)

Backend for [IPFS (InterPlanetary File System)](https://ipfs.io).

## Install

```bash
go get github.com/rgglez/go-storage/services/ipfs
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/ipfs"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

// Connect to a local IPFS node
sto, err := ipfs.NewStorager(
    ps.WithEndpoint("http:localhost:5001"),
    ipfs.WithGateway("http:localhost:8081"),
    ps.WithWorkDir("/optional/path/"),
)
```

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/ipfs" // register ipfs factory
)

// Local daemon and gateway
store, err := services.NewStoragerFromString(
    "ipfs:///?endpoint=http:localhost:5001&gateway=http:localhost:8081",
)

// Remote IPFS node
store, err = services.NewStoragerFromString(
    "ipfs:///?endpoint=https:ipfs.example.com&gateway=https:gateway.example.com",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `ipfs` | |
| work_dir | `/` | Optional IPFS path prefix |
| `endpoint` | `http:localhost:5001` | IPFS HTTP API address |
| `gateway` | `http:localhost:8081` | HTTP gateway for CID reads |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `endpoint` | string | Yes | IPFS HTTP API address |
| `gateway` | string | Yes | Gateway address, including the protocol |
| `work_dir` | string | No | Working directory (IPFS path). Defaults to `/` |

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Copier` | Yes | `Copy` |
| `Mover` | Yes | `Move` |
| `Direr` | Yes | `CreateDir` |
| `StorageHTTPSigner` | Partial | `QuerySignHTTPRead` |

## Public gateway reads

**The URL returned by `QuerySignHTTPRead` has no signature or expiration.**
This legacy method resolves the file to a CID and returns a GET request to
`/ipfs/<CID>`. The gateway controls access. Anyone who can reach a public
gateway and obtain the CID may read the content while it is available.
Do not use the duration argument to enforce an access deadline.

[The gateway test](../../../services/ipfs/tests/storage_test.go) checks that a
one-second URL still works after two seconds. Signed writes and deletions
return `types.ErrNotImplemented`.

## Notes

- Requires a running IPFS daemon with the HTTP API accessible.
- Objects in IPFS are content-addressed; once written, their CID is immutable.

## References

- [IPFS documentation](https://docs.ipfs.tech)
- [IPFS HTTP API reference](https://docs.ipfs.tech/reference/kubo/rpc/)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/ipfs)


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
