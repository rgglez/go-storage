# ocios — Oracle Cloud Infrastructure Object Storage

[![Go Reference](https://pkg.go.dev/badge/github.com/rgglez/go-storage/services/ocios.svg)](https://pkg.go.dev/github.com/rgglez/go-storage/services/ocios)
[![Status](https://img.shields.io/badge/status-beta-yellow)](https://github.com/rgglez/go-storage)

Backend for [Oracle Cloud Infrastructure (OCI) Object Storage](https://www.oracle.com/cloud/storage/object-storage/).

> **Beta**. The adapter passed local HTTPS tests with temporary API keys.
> We still need verification against a hosted OCI tenancy.

## Install

```bash
go get github.com/rgglez/go-storage/services/ocios
```

## Usage

```go
import (
    "github.com/rgglez/go-storage/services/ocios"
    ps "github.com/rgglez/go-storage/v5/pairs"
)

srv, store, err := ocios.New(
    ps.WithCredential("file:/home/user/.oci/config"),
    ps.WithName("my-bucket"),
    ps.WithLocation("us-ashburn-1"),
    ocios.WithCompartment("<compartment_ocid>"),
    ps.WithWorkDir("/optional/prefix/"),
)
```

Use `ocios.NewStorager` for one bucket or `ocios.NewServicer` for bucket
administration. Constructors load the signing key locally. The first operation
looks up the tenancy namespace unless you pass `ocios.WithNamespace("my_namespace")`.
A namespace is distinct from the compartment OCID.

## Connection String

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/ocios" // register ocios factory
)

store, err := services.NewStoragerFromString(
    "ocios://my-bucket/data/?credential=file:/home/user/.oci/config&location=us-ashburn-1",
)
```

| Component | Example | Notes |
|-----------|---------|-------|
| scheme | `ocios` | |
| name | `my-bucket` | Bucket name — placed right after `://` |
| work_dir | `/data/` | Optional key prefix |
| `credential` | `file:/home/user/.oci/config` | Path to OCI configuration file |
| `location` | `us-ashburn-1` | Required OCI region identifier |

## Configuration

| Pair | Type | Required | Description |
|------|------|----------|-------------|
| `credential` | string | Yes | OCI config file path. Format: `file:<path>` |
| `name` | string | Storage only | Bucket name |
| `namespace` | string | No | Object Storage namespace. Defaults to the result of GetNamespace. |
| `compartment` | string | For bucket creation and listing | Compartment OCID. Pass it with `ocios.WithCompartment`. |
| `location` | string | Yes | OCI region identifier (e.g. `us-ashburn-1`, `eu-frankfurt-1`) |
| `work_dir` | string | No | Working directory (key prefix). Defaults to `/` |

Use a trusted [OCI configuration file](https://docs.oracle.com/en-us/iaas/Content/API/Concepts/sdkconfig.htm)
with a `[DEFAULT]` API key profile containing `user`, `tenancy`, `fingerprint`
and `key_file`. The adapter reads an unencrypted RSA private key in PKCS#1 or
PKCS#8 PEM format (at least 2048 bits). Keep both files private. Paths in
`key_file` may be absolute, relative to the config file or start with `~/`.
Session tokens and instance principals are unsupported. The explicit `location`
selects the commercial endpoint `https://objectstorage.<region>.oraclecloud.com`.
The adapter uses [OCI request signatures](https://docs.oracle.com/en-us/iaas/Content/API/Concepts/signingrequests.htm)
and the Go standard library.

## Supported Interfaces

<!-- Generated from internal/cmd/meta.go. Update with: go run ./internal/cmd/audit -docs -->

| Interface | Supported | Operations |
|-----------|-----------|------------|
| `Storager` | Yes | `Create`, `Delete`, `List`, `Metadata`, `Read`, `Stat`, `Write` |
| `Servicer` | Yes | `Create`, `Delete`, `Get`, `List` |
| `Multiparter` | Yes | `CompleteMultipart`, `CreateMultipart`, `ListMultipart`, `WriteMultipart` |

Bucket `Get` checks existence with HEAD. Bucket `Delete` affects the entire
bucket and never recursively removes objects. For object operations, absolute
paths start at the bucket root. Relative paths use `work_dir`. Prefix listings
are recursive. Directory listings use the `/` delimiter. The adapter supports
ranged reads, empty objects and writes with an explicit byte count.

## Resuming a listing

After processing the last entry on a page, save a nonempty
`it.ContinuationToken()`. Repeat the same call with the same path and
options and add `ps.WithContinuationToken(token)`.

For prefix and directory listings, the token identifies the first key on
the next page. Bucket listings, pending uploads and `ListMultipart` use
`opc-next-page`. Keep the compartment for buckets and the key and upload
ID for parts. OCI lists pending uploads across the bucket, so the adapter
can read several pages before finding another matching key.

## Multipart uploads

Save the object path and the upload ID returned by `CreateMultipart`. Resume
with `Stat(path, pairs.WithMultipartID(id))` and `ListMultipart`. Use zero-based
part indices. The adapter converts them to OCI part numbers and sorts the
selected parts by index at commit. `ListModePart` filters bucket-wide uploads by
prefix on the client. Use `Delete(path, pairs.WithMultipartID(id))` to abort a
pending upload while keeping the published object. Incomplete uploads can incur
storage charges. See [Oracle's multipart API](https://docs.oracle.com/en-us/iaas/Content/Object/Tasks/usingmultipartuploads_topic-Using_the_Multipart_Upload_API.htm)
and [Object Storage limits](https://docs.oracle.com/en-us/iaas/Content/Object/Concepts/objectstorageoverview.htm).

## Integration tests

From `services/ocios`, set `STORAGE_OCIOS_CREDENTIAL=file:/absolute/path/to/config`
and `STORAGE_OCIOS_LOCATION` privately. Optionally set `STORAGE_OCIOS_NAMESPACE`.
Use only disposable resources you are authorized to manage.

- Set `STORAGE_OCIOS_NAME` to an existing test bucket and run
  `STORAGE_OCIOS_INTEGRATION_TEST=on go test -race -count=1 -v ./tests`.
  The tests write objects under random prefixes and create multipart uploads.
- To test bucket administration, set `STORAGE_OCIOS_COMPARTMENT` to a
  compartment OCID and run
  `STORAGE_OCIOS_SERVICE_TEST=on go test -race -count=1 -v -run '^TestServicer$' ./tests`.
  The test creates, lists and deletes a temporary bucket.

Check for leftover objects, versions, pending uploads and buckets after the run.
See [Help wanted](../CONTRIBUTING.md#help-wanted) for reporting instructions.

## References

- [OCI Object Storage documentation](https://docs.oracle.com/en-us/iaas/Content/Object/home.htm)
- [Go package reference](https://pkg.go.dev/github.com/rgglez/go-storage/services/ocios)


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
