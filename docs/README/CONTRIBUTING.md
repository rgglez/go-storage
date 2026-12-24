# Contributing to go-storage

First off, thanks for taking the time to contribute!

> **Important**: The original author ([Xuanwo](https://github.com/Xuanwo)) abandoned this project. All new contributions should be directed to the active fork at **[rgglez/go-storage](https://github.com/rgglez/go-storage)**. Please do not open issues or pull requests against the original repository.

Before contributing, please read the [Architecture Overview](ARCHITECTURE.md) to understand how the system is structured, particularly the code generation pipeline and the manual vs. generated split in service implementations.

## Help wanted

We’re looking for volunteers who already have authorized access to a real account with one of the providers below. Please run the checks for your provider and [report your results](#running-and-reporting-a-check). You do not need to buy a subscription or share access. A reproducible Debian setup or a local emulator that covers one of these gaps is equally useful. See the [local test environment](../../ENTORNO-PRUEBAS.md) for existing coverage.

### Checks that need provider access

Use a disposable bucket, share or folder with synthetic data. The suites create, overwrite and delete objects and may incur charges. The shared [`TestResumeListing`](../../tests/continuation.go) writes and deletes 201 empty objects under a fresh prefix and checks both prefix and directory listings. Check your limits first and remove leftover test data and unfinished uploads afterwards.

| Service and module | What to verify |
|---|---|
| Huawei Cloud OBS (`obs`) | Run `TestStorage`, `TestMultiparter` and `TestMultipartRoundTrip` against a regional endpoint. Check range reads across parts, aborting an upload without deleting an existing object, and the provider's responses to a disallowed storage class or a small non-final part. MinIO covered the basic workflow. MinIO passed `TestResumeListing`. Repeat it on OBS and check that listing pending uploads resumes between two upload IDs for the same key. The local SDK tests simulated that boundary and paginated part lists. |
| Azure Blob Storage (`azblob`) | Set `STORAGE_AZBLOB_INTEGRATION_TEST=on` and use a disposable container with [these settings](../../services/azblob/tests/utils_test.go). Run the [transfer tests](../../services/azblob/tests/transfer_test.go). Azurite 3.35.0 passed `TestBlocker`, `TestBlockPublication` and `TestBlockTransferSizes`. Check that Azure preserves published bytes after a failed commit and accepts empty blocks. On an account that supports page blobs, repeat `TestPager`, `TestPageReplacement` and `TestPageMaxUpdate` to confirm sparse writes, replacement and a 4 MiB update. Repeat `TestCopier`, `TestMultiparter`, `TestIndependentUploads` and `TestEmptyPart`. Try a large copy that returns a pending status and a private source with SAS credentials. Check access tiers on `Copy`, `CombineBlock` and `CompleteMultipart`, customer-provided keys with encryption scopes and cleanup of abandoned uploads by a lifecycle rule on `.go-storage-multipart-v1/`. Run `TestResumeListing` to compare Azure with Azurite across 201 blobs. Check container and pending-upload listings across page boundaries, including a page filtered out by the requested prefix. Local HTTP fixtures covered these cases. Run `TestImmediateAppend` to confirm the append visibility observed in Azurite. |
| Google Cloud Storage (`gcs`) | Unset `STORAGE_EMULATOR_HOST`, set `STORAGE_GCS_INTEGRATION_TEST=on` and run the [integration suite](../../services/gcs/tests/transfer_test.go) against a test bucket with OAuth credentials. Check that a mismatched `WithContentMd5` is rejected and that compose refuses a part replaced after it was listed. Check that a compose replacing an object sets the new content type. `TestListPages` checks 201 keys and reopens the listing if GCS returns a token. With enough synthetic entries to span multiple pages, verify [resumption](services/gcs.md#resuming-a-listing) for objects, pending uploads and parts. Use existing buckets if authorized to list them. Local HTTP tests simulated these boundaries. Report storage class, early deletion and soft delete behavior for the temporary parts. fake-gcs-server 1.52.3 does not verify MD5 hashes or compose generations and does not paginate. |
| Amazon S3 (`s3`) | Set `STORAGE_S3_INTEGRATION_TEST=on` and run [`TestHTTPSigner`, `TestSignedUploadPart` and `TestExpiredSignedDelete`](../../services/s3/tests/storage_test.go) with a regional bucket and a synchronized clock. MinIO accepted the multipart workflow and rejected an expired DELETE. Check the expected owner header and KMS permissions with authorized test keys. In a versioned bucket, check delete markers and remove test versions. |
| MinIO (`minio`) | Run the `tests/` suite against a current MinIO AIStor release or another S3-compatible server. On an erasure-coded deployment, check `WithStorageClass` with `REDUCED_REDUNDANCY` on `Write` and `CreateMultipart`. Report whether pending uploads can be listed with a key prefix shorter than the object key. The local single-drive server built from RELEASE.2025-10-15 covered the basic workflow and lists them only for the exact key. [TestResumeListing](../../services/minio/tests/storage_test.go) passed locally. Please compare resumed directory pages containing both files and prefixes on your deployment. Only simulated responses covered multipart page boundaries. |
| Alibaba Cloud OSS (`oss`) | Use a bucket created after September 2025 to confirm that signature V4 is accepted in headers and signed URLs. If you have a custom domain, repeat with `STORAGE_OSS_LOCATION` set to the region. Check metadata lookup with `HEAD ?objectMeta`, symbolic links, append offsets, multipart completion and repeated abort. The local emulator covers only part of the workflow. A local HTTP receiver checked the signed requests and completion XML. Set `STORAGE_OSS_INTEGRATION_TEST=on` and run [`TestSignedTransfers`](../../services/oss/tests/storage_test.go) to verify provider acceptance, ETags and preservation of an existing object after abort. Check expired requests separately. Repeat `TestResumeListing` against OSS. OSS Emulator passed both object modes with 201 objects. Check mixed directory pages, bucket markers, pending uploads sharing a key and part markers on signed and SDK requests. These cases used simulated responses or local request inspection. Run `TestAppend` and `TestImmediateAppend` to check that each append is readable before `CommitAppend`. OSS Emulator returned incorrect next positions, so only a local HTTP receiver covered consecutive offsets. |
| Azure Files (`azfile`) | Set `STORAGE_AZFILE_INTEGRATION_TEST=on` for a disposable share and run [`TestStorage`, `TestDir`, `TestAppender` and `TestWriteRanges`](../../services/azfile/tests/storage_test.go). Check nested listings, range reads, append ETags and recovery after a failed range write. `TestWriteRanges` writes and reads back files of 4 MiB, 4 MiB + 1 byte and 8 MiB + 1 byte, with and without `WithContentMd5`. Local tests simulated FileREST. Please [resume](services/azfile.md#resuming-a-listing) a nested directory and a file prefix listing with over 200 entries each. Check paths for omissions and duplicates. If authorized, check the same behavior across pages of existing shares. With separate share administration rights, set `STORAGE_AZFILE_SERVICE_TEST=on` to run `TestServicer`. It creates and deletes a new share, which may incur charges. |
| Storj (`storj`) | All six [integration tests](../../services/storj/tests/storage_test.go) passed on [TestPlanet over TCP](../../ENTORNO-PRUEBAS.md#alternativa-local-con-testplanet-y-postgresql). If you have authorized access to a disposable project on a hosted satellite, run `TestStorager`, `TestResumeDirectory` and `TestInterruptedWrite` in a test bucket with `STORAGE_STORJ_INTEGRATION_TEST=on`. With bucket administration rights, set `STORAGE_STORJ_SERVICE_TEST=on` to run `TestServicer`, `TestNonEmptyBucket` and `TestResumeBuckets`. Please check which buckets a restricted grant can list and how denied operations behave. Report any differences over QUIC if available. Never share the serialized grant. |
| Baidu Cloud BOS (`bos`) | Run [`TestMultiparter`, `TestMultipartRoundTrip` and `TestAppender`](../../services/bos/tests/storage_test.go) against a regional endpoint. Check that creating an appendable object replaces a disposable key, that a stale offset of zero fails, and that range reads and metadata are correct after overwriting. Check that `Stat` on a missing object matches `services.ErrObjectNotExist`. Local tests simulated the service. With `STORAGE_BOS_INTEGRATION_TEST=on`, run [`TestResumeListing`](../../services/bos/tests/storage_test.go) and verify part resumption separately. Please report how BOS handles simultaneous uploads for the same key at a page boundary when only a key marker is available. |
| Tencent Cloud COS (`cos`) | Run the `tests/` suite, including `TestAppender` and `TestCopier`, against a bucket. Verify bucket and region selection, virtual directories, part listing, completion and abort. Check that the first append sets the content type, that a stale append position is rejected, that `CreateAppend` replaces a normal object, and that `Copy` keeps the source content type and fails for an appendable source. An in-memory HTTP server covered the request flow only. Run [`TestResumeListing`](../../services/cos/tests/storage_test.go) with `STORAGE_COS_INTEGRATION_TEST=on`. Compare pending upload IDs across a page boundary for two uploads of one key. Verify part markers with nonconsecutive part numbers. |
| Qiniu Kodo (`kodo`) | Run [`TestMultiparter` and `TestMultipartRoundTrip`](../../services/kodo/tests/storage_test.go) with a working download domain. Check regional upload discovery, MD5 validation, pagination and recovery from a saved upload ID in a new client. Please also check storage class, byte ranges and directory listing. Local tests simulated the endpoints. Use a stable prefix with more than 1,000 entries to compare [resumed listings](services/kodo.md#resuming-a-listing) with a complete run. Verify part markers across pages of the same upload. |
| QingCloud QingStor (`qingstor`) | Check append, links and multipart uploads. A local HTTP receiver checked request construction and completion JSON. Set `STORAGE_QINGSTOR_INTEGRATION_TEST=on` and run [`TestSigner` and `TestSignedTransfers`](../../services/qingstor/tests/storage_test.go) to verify signed GET and PUT, part number zero, completion, repeated abort and deletion. Report whether expired requests are rejected in a separate check. Run [`TestResumeListing`](../../services/qingstor/tests/storage_test.go). SDK mocks covered bucket offsets, directory-only pages and two uploads of one key. Please check these cases and how `count` and `part_number_marker` behave with gaps between part numbers. Run `TestAppend` and `TestImmediateAppend` to check that an empty object and each append are readable before `CommitAppend`. Only a local HTTP receiver covered this. |
| Dropbox (`dropbox`) | The [live tests](../../ENTORNO-PRUEBAS.md#2026-12-22--f64--integración-con-dropbox) covered append, replacement, moves and resuming folder and recursive listings. Recovery after an interrupted replacement was [simulated locally](../../services/dropbox/transfer_test.go). Please use an [isolated app folder](../../services/dropbox/tests/README.md) and synthetic data to verify that a failed transfer restores the previous destination. If `TestDir` intermittently fails during concurrent writes, report the HTTP status and retry interval without sharing tokens or request headers. |
| Google Drive (`gdrive`) | Set `STORAGE_GDRIVE_INTEGRATION_TEST=on` and run [`TestCopier` and `TestMover`](../../services/gdrive/tests/storage_test.go) in a disposable folder. Our local tests simulated Drive responses. Please check that moving between folders preserves the file ID and that replacing a file sends only the previous destination to the trash. Report any permission errors. Also check duplicate names and range reads. In a folder with over 200 entries, [resume the listing](services/gdrive.md#resuming-a-listing) on each page and compare it with an uninterrupted run. Report what happens if Drive rejects a saved token. Review the trash for test files afterwards. |
| Oracle OCI Object Storage (`ocios`) | The [local HTTPS tests](../../services/ocios/api_test.go) verify signatures and simulate OCI responses. If you have authorized access to an isolated commercial-region bucket, run [`TestStorager`, `TestMultiparter` and `TestMultipartRoundTrip`](../../services/ocios/tests/storage_test.go) with [these settings](services/ocios.md#integration-tests). Check namespace discovery, keys containing spaces or slashes, range reads, paging, ETags and recovery after abort. Only with separate bucket administration rights, run `TestServicer` in a disposable compartment. Check IAM denials, storage costs and any leftover versions or unfinished uploads. Never share a profile, key or signed request. Compare [resumed listings](services/ocios.md#resuming-a-listing) with a full run, especially when an entire upload page falls outside the requested prefix. |
| Microsoft OneDrive (`onedrive`) | Check empty files, single-byte reads, resuming a listing and cancellation during a multi-chunk upload. |
| UCloud US3 (`us3`) | We simulated the [bucket API](../../services/us3/service_test.go) and tested object operations and multipart uploads with MinIO. With existing authorized access, follow the [US3 setup](services/us3.md#integration-tests). Run [`TestBucketLookup`](../../services/us3/tests/storage_test.go) with API keys to check regional and project selection. Run `TestStorager`, `TestMultiparter`, `TestMultipartRoundTrip` and `TestFailedCommit` with a scoped token to check range reads, 8 MiB parts, ETags, resumption and abort. If authorized to manage buckets, separately check private creation and deletion after the 20-minute restriction. Check for leftover uploads, objects and buckets to avoid charges. Run [`TestResumeListing`](../../services/us3/tests/storage_test.go) with `STORAGE_US3_INTEGRATION_TEST=on`. Verify pending uploads and parts across pages. With read access to more than 20 buckets, check that a saved offset preserves regional ordering. |
| CephFS (`cephfs`) | A single-node MicroCeph lab covered the [storage, directory, copy, move, link and append suites](../../services/cephfs/tests/storage_test.go). If you have authorized access to a multi-node test cluster, run them with `STORAGE_CEPHFS_INTEGRATION_TEST=on` and `STORAGE_CEPHFS_WORK_DIR` pointing to a disposable directory on a Linux kernel mount. Please report how quota errors affect an existing file during replacement and whether reads resume after a scheduled metadata server failover. Use synthetic data and check for leftover temporary directories. |
| UPYUN USS (`uss`) | Run [`TestMultiparter` and `TestMultipartRoundTrip`](../../services/uss/tests/storage_test.go) in a private test service. Check [temporary storage and cleanup](services/uss.md#multipart-uploads), part metadata, directory pagination and error `42900007` after a recent PUT. Verify range reads, length and MD5 as well. Local tests used simulated responses. The [local simulation](../../services/uss/transfer_test.go) covered resuming two uploads of the same key and skipping session files. Please compare [resumed results](services/uss.md#resuming-a-listing) with a full run across 100-entry pages. |
| WebDAV (`webdav`) | The [five integration tests](../../services/webdav/tests/storage_test.go) passed against local rclone 1.70.3. If you have authorized access to Nextcloud, ownCloud or Apache mod_dav, follow the [test setup](services/webdav.md#integration-tests) in a disposable collection. Check Basic authentication over HTTPS, names with spaces and Unicode, range reads, directory listings and overwriting files with COPY and MOVE. Report any redirects, locking errors or differences in PROPFIND responses. Check for leftover test collections, versions and trash. |

Bucket or container operations (`Create`, `Get`, `List` and `Delete` on a `Servicer`) have no integration tests in `azblob`, `bos`, `cos`, `gcs`, `kodo`, `obs`, `oss`, `qingstor` and `s3`. The [MinIO test](../../services/minio/tests/storage_test.go) can serve as a model. Run it only with an account where you may create and delete buckets. The [service status page](SERVICE-STATUS.md) shows what each module needs to become Stable.

For services already covered by emulators, reports are most useful for differences in provider behavior. Examples include Amazon S3 (`s3`) regional signing and KMS permissions. Use only resources you already control.

### Local ZIP checks

No provider account is needed for [ZIP](services/zip.md). The [tests](../../services/zip/storage_test.go)
use temporary archives. Local checks covered Info-ZIP and Python, including
a Python ZIP64 member read at offset 4 GiB. If you use another ZIP writer,
such as 7-Zip, please compare the listing and a range near the end of a
large stored or deflated member with your extractor. Report the writer
version, compression method, offset, byte count and whether the bytes matched.
Please also compare [resumed directory listings](services/zip.md#resuming-a-listing) when members of one directory are separated by more than 256 entries.
Keep private archives and filenames out of the report.

### Running and reporting a check

For modules with a `tests/` directory, inspect the setup and test files there for the exact environment variables and supported cases. Run from the provider module. For example, after setting `STORAGE_OBS_ENDPOINT`, `STORAGE_OBS_NAME` and `STORAGE_OBS_CREDENTIAL` privately, run the following from the repository root.

```bash
(
  cd services/obs || exit 1
  STORAGE_OBS_INTEGRATION_TEST=on go test -mod=readonly -race -count=1 -v ./tests
)
```

For another module, change the directory and use its own `STORAGE_<MODULE>_INTEGRATION_TEST` flag. Confirm that the relevant tests ran. A skipped test does not establish support. Some checks in the table require a small additional test.

For FTP, HDFS and IPFS, the [local lab instructions](../../ENTORNO-PRUEBAS.md#2026-12-20--sondas-de-ftp-hdfs-e-ipfs)
also show how to enable the root constructor checks with the same settings.
These checks compare the instance features with the provider metadata.
Run the module suites separately to test transfers.

[Open an issue](https://github.com/rgglez/go-storage/issues/new) or submit a pull request with the commit ID, Go version, operating system, provider, region, test names, expected behavior and actual results. Include any skipped cases. Remove credentials, tokens, signed URLs, account identifiers and private data from all examples and logs.

## Did you find a bug?

- Ensure the bug was not already reported by searching for existing issues in both:
  - The active fork: [rgglez/go-storage Issues](https://github.com/rgglez/go-storage/issues)
  - The original (archived) repository: [beyondstorage/go-storage Issues](https://github.com/beyondstorage/go-storage/issues)
- If the bug is not reported yet, open a new issue at [rgglez/go-storage](https://github.com/rgglez/go-storage/issues) with the following information:
  - Bug description
  - Library commit ID
  - Minimal reproduction code

## Did you write a patch that fixes a bug?

- Open a new GitHub pull request with the patch.
- Ensure the PR description clearly describes the problem and solution. Include the relevant issue number if applicable.
- Add unittest for this bug.

## Did you change an example or a public signature?

Every fenced block marked `go` in the READMEs and in `docs/README` is type-checked
against the current code. Connection strings in the examples are parsed as well.
Run the check from the repository root:

```bash
STORAGE_AUDIT_TEST=on go test -count=1 -run TestDocumentedExamples ./internal/cmd/audit
```

- A block with a `package` clause must compile as a complete program.
- Other blocks may omit common imports and use variables such as `store`, `r`,
  `w`, `ctx`, `size` and `key`. The [test](../../internal/cmd/audit/examples_test.go)
  lists them.
- Mark excerpts of internal code as `go ignore`. They are not checked, so
  compare them with the source by hand.

## Did you change an adapter or its tests?

The status of each service follows the rules in [SERVICE-STATUS.md](SERVICE-STATUS.md).
Repeat the module's suite and run the check from the repository root:

```bash
STORAGE_AUDIT_TEST=on go test -count=1 -run TestServiceStatus ./internal/cmd/audit
```

## Do you intend to implement a new service?

- `Storager` must be implemented, others can be optional.
- Add support in `coreutils.Open`.
- Add unittests as best effort.

## Do you intend to change public API?

- Open a new Github Issue for discuss.
- After achieve consensus, add a proposal in `docs/design` and submit a PR.
- Implement a proposal and change status to `candidate`

> In next release, relevant proposal statue will be updated to `finished`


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
