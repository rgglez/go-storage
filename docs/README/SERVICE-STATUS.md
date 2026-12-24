# Service status

The status says how much evidence supports an adapter. It follows from the rules
below, and `TestServiceStatus` checks them. It is not a service level agreement.

## Rules

| Status | Requirements |
|---|---|
| **Stable** | The evidence level is Real or Local. Tests at that level call every enabled operation. The last complete run had no failures and nothing else is pending. |
| **Beta** | Tests at the declared level call every basic `Storager` operation, but at least one requirement for Stable is missing. The table says which. |
| **Alpha** | At least one enabled basic operation has no test at the declared level. |

The basic operations are `Delete`, `List`, `Read`, `Stat` and `Write`. `Create`
and `Metadata` build local values without contacting the service, so the rules
ignore them. Enabled operations are those of the "Supported Interfaces" table in
each provider page.

| Evidence | Meaning |
|---|---|
| **Real** | The integration suite in `tests/` ran against the hosted service or the server software that defines the backend. For a protocol such as FTP or WebDAV, any independent server counts. |
| **Substitute** | The integration suite ran against an emulator or a compatible server from another project. Differences in signing, permissions, limits and errors can remain. |
| **Simulated** | Only the tests of the module ran, against HTTP servers or mocks written for this repository. |
| **Local** | The backend needs no server, so the tests use it directly. |

Runs use `go test -race -count=1`. A skipped test counts only if the adapter does
not declare the operation.

## Services

"Not covered" lists the enabled operations that no test calls at that level.
The results of each run are in the [test log](../../ENTORNO-PRUEBAS.md) (in Spanish).

| Service | Status | Evidence | Tested against | Not covered | Needed for Stable |
|---|---|---|---|---|---|
| [azblob](services/azblob.md) | Beta | Substitute | Azurite 3.35.0 | `Servicer.Create`, `Servicer.Delete`, `Servicer.Get`, `Servicer.List` | A run against an Azure storage account and tests for the container operations. |
| [azfile](services/azfile.md) | Beta | Simulated | Local FileREST server | `CreateDir` | A run against an Azure file share. |
| [bos](services/bos.md) | Beta | Simulated | Local HTTP server | `Servicer.Create`, `Servicer.Delete`, `Servicer.Get`, `Servicer.List` | A run against BOS and tests for the bucket operations. |
| [cephfs](services/cephfs.md) | Stable | Real | MicroCeph, one node, kernel mount | None | None |
| [cos](services/cos.md) | Beta | Simulated | Local HTTP server | `Servicer.Create`, `Servicer.Delete`, `Servicer.Get`, `Servicer.List`, `CompleteMultipart`, `CreateMultipart`, `WriteMultipart` | A run against COS and tests for the bucket operations. |
| [dropbox](services/dropbox.md) | Beta | Real | Dropbox account | None | One complete run without failures. On 2026-12-22 two `CreateDir` calls failed in `TestDir`. The test passed when repeated. |
| [fs](services/fs.md) | Stable | Local | Linux file system | None | None |
| [ftp](services/ftp.md) | Stable | Real | vsftpd | None | None |
| [gcs](services/gcs.md) | Beta | Substitute | fake-gcs-server 1.52.3 | `Servicer.Create`, `Servicer.Delete`, `Servicer.Get`, `Servicer.List` | A run against a Google Cloud bucket and tests for the bucket operations. |
| [gdrive](services/gdrive.md) | Beta | Simulated | Local HTTP server | None | A run against Google Drive. |
| [hdfs](services/hdfs.md) | Stable | Real | Hadoop 3.4.1, one node | None | None |
| [ipfs](services/ipfs.md) | Stable | Real | Kubo | None | None |
| [kodo](services/kodo.md) | Beta | Simulated | Local HTTP server | `Servicer.Create`, `Servicer.Delete`, `Servicer.Get`, `Servicer.List`, `CreateDir` | A run against Kodo and tests for the bucket operations. |
| [memory](services/memory.md) | Stable | Local | Process memory | None | None |
| [minio](services/minio.md) | Stable | Real | MinIO RELEASE.2025-10-15, one drive | None | None |
| [obs](services/obs.md) | Beta | Substitute | MinIO | `Servicer.Create`, `Servicer.Delete`, `Servicer.Get`, `Servicer.List` | A run against Huawei Cloud OBS and tests for the bucket operations. |
| [ocios](services/ocios.md) | Beta | Simulated | Local HTTPS server that verifies signatures | None | A run against an OCI tenancy. |
| [onedrive](services/onedrive.md) | Beta | Simulated | Local HTTP server | None | A run against OneDrive. |
| [oss](services/oss.md) | Beta | Simulated | Local HTTP server. OSS Emulator 1.0.0 passes only part of the suite. | `Servicer.Create`, `Servicer.Delete`, `Servicer.Get`, `CompleteMultipart`, `CreateDir`, `CreateLink`, `CreateMultipart`, `QuerySignHTTPRead`, `WriteMultipart` | A run against OSS and tests for the bucket operations. |
| [qingstor](services/qingstor.md) | Beta | Simulated | Local HTTP server and SDK mocks | `CompleteMultipart`, `CreateDir`, `CreateLink`, `CreateMultipart`, `ListMultipart`, `QuerySignHTTPRead`, `QuerySignHTTPWrite`, `WriteMultipart` | A run against QingStor, plus integration tests for the bucket operations, `Copy`, `Move` and `Fetch`. |
| [s3](services/s3.md) | Beta | Substitute | MinIO | `Servicer.Create`, `Servicer.Delete`, `Servicer.Get`, `Servicer.List` | A run against Amazon S3 and tests for the bucket operations. |
| [storj](services/storj.md) | Stable | Real | TestPlanet from Storj v1.143.2, one satellite and four nodes over TCP | None | None |
| [tar](services/tar.md) | Stable | Local | Temporary archives | None | None |
| [us3](services/us3.md) | Beta | Substitute | MinIO, object API only | `Servicer.Create`, `Servicer.Delete`, `Servicer.Get`, `Servicer.List` | A run against UCloud US3, plus integration tests that create and delete a bucket. |
| [uss](services/uss.md) | Beta | Simulated | Local HTTP server | `CreateDir` | A run against UPYUN, plus integration tests for `CreateDir`, `Stat`, `Write` and the other basic operations. |
| [webdav](services/webdav.md) | Stable | Real | rclone 1.70.3 | None | None |
| [zip](services/zip.md) | Stable | Local | Temporary archives, Info-ZIP and Python | None | None |

## Restrictions

These are the main limits to consider when choosing a service. The provider pages
describe the rest.

| Service | Restrictions |
|---|---|
| [azblob](services/azblob.md) | `Write` accepts up to 5,000 MiB. Copy, multipart, block and page operations reject customer-provided keys. `Servicer.Get` does not check that the container exists. |
| [azfile](services/azfile.md) | `Write` sends the whole file as one range, and Azure accepts [at most 4 MiB per range](https://learn.microsoft.com/en-us/rest/api/storageservices/put-range). Use the append operations for larger files. Appends need a single writer. |
| [bos](services/bos.md) | `Write` accepts up to 5 GiB. Pending uploads cannot be resumed with a listing token. |
| [cephfs](services/cephfs.md) | Linux kernel mount only. Append needs a single writer. `Delete` is not recursive. |
| [cos](services/cos.md) | `Copy` accepts up to 5 GB and rejects appendable objects. `CreateAppend` deletes the existing object. |
| [dropbox](services/dropbox.md) | `Write` accepts up to 150 MiB. Replacing a file with `Copy` or `Move` is not atomic. |
| [fs](services/fs.md) | `Fetch` and `Write` replace files in place, so an interrupted transfer can leave a partial file. |
| [ftp](services/ftp.md) | The working directory must exist. One server implementation tested. |
| [gcs](services/gcs.md) | Multipart uploads are built from temporary objects and compose requests. Copying objects with customer-supplied keys is not supported. |
| [gdrive](services/gdrive.md) | Replacing a file is not atomic. Paths with duplicate names are rejected. |
| [hdfs](services/hdfs.md) | One server version tested, without Kerberos or high availability. |
| [ipfs](services/ipfs.md) | Needs the RPC API of the node. Signed reads need a gateway. |
| [kodo](services/kodo.md) | `ListModePart` finds only the uploads of the current client. `Write` deletes the existing object before uploading. |
| [memory](services/memory.md) | Data is lost when the process exits. |
| [minio](services/minio.md) | `Servicer.Get` does not check that the bucket exists. The server lists pending uploads only for an exact key. |
| [obs](services/obs.md) | `Write` accepts up to 5 GiB. |
| [ocios](services/ocios.md) | API key profiles and commercial regions only. No session tokens or instance principals. |
| [onedrive](services/onedrive.md) | `Write` rejects a whole-file MD5. |
| [oss](services/oss.md) | `Write` accepts up to 5 GiB. `CreateAppend` deletes the existing object. |
| [qingstor](services/qingstor.md) | `Write` accepts up to 5 GiB. Part listings cannot be resumed. `CreateAppend` deletes the existing object. |
| [s3](services/s3.md) | `Write` and `Copy` accept up to 5 GiB. `Servicer.Get` does not check that the bucket exists. |
| [storj](services/storj.md) | Needs a serialized access grant. Hosted satellites and QUIC were not tested. |
| [tar](services/tar.md) | Read-only. |
| [us3](services/us3.md) | `Write` accepts up to 1 GiB. Parts have a fixed size of 8 MiB. |
| [uss](services/uss.md) | Parts have a fixed size of 8 MiB. Completing an upload downloads and uploads every part again. |
| [webdav](services/webdav.md) | No recursive listings or resume tokens. No locks. One server implementation tested. |
| [zip](services/zip.md) | Read-only. No encrypted members or symbolic links. |

## Changing a status

1. Run the integration suite of the module. See [Running and reporting a check](CONTRIBUTING.md#running-and-reporting-a-check).
2. Record the date, revision, server version and the passed, failed and skipped
   tests in the pull request.
3. Update the row above, the badge of the provider page, the table in the
   [README](../../README.md) and the tiers in [ARCHITECTURE.md](ARCHITECTURE.md#1-project-overview).
4. Run the check from the repository root:

```bash
STORAGE_AUDIT_TEST=on go test -count=1 -run TestServiceStatus ./internal/cmd/audit
```

The check reads the test sources. It can tell that a test calls an operation, but
not that the test ran or passed. Reviewers must confirm that from the reported run.
After changing the code of an adapter, repeat its suite. If that is not possible,
lower the evidence level.

## License

Copyright 2024 go-storage authors

Licensed under the Apache License, Version 2.0. See [LICENSE](../../LICENSE).
