![go-storage](./logo.webp)

# go-storage

[![Go dev](https://pkg.go.dev/badge/github.com/rgglez/go-storage/v5)](https://pkg.go.dev/gitub.com/rgglez/go-storage/v5)
[![Ask DeepWiki](https://deepwiki.com/badge.svg)](https://deepwiki.com/rgglez/go-storage)
[![License](https://img.shields.io/badge/license-apache%20v2-blue.svg)](https://github.com/rgglez/go-storage/blob/master/LICENSE)
[![Build Test](https://github.com/rgglez/go-storage/actions/workflows/build-test.yml/badge.svg)](https://github.com/rgglez/go-storage/actions/workflows/build-test.yml)
[![Cross Build](https://github.com/rgglez/go-storage/actions/workflows/cross-build.yml/badge.svg)](https://github.com/rgglez/go-storage/actions/workflows/cross-build.yml)
[![Unit Test](https://github.com/rgglez/go-storage/actions/workflows/unit-test.yml/badge.svg)](https://github.com/rgglez/go-storage/actions/workflows/unit-test.yml)
![GitHub stars](https://img.shields.io/github/stars/rgglez/go-storage?style=social)
![GitHub forks](https://img.shields.io/github/forks/rgglez/go-storage?style=social)

A **vendor-neutral** storage library for Golang.

## 📚 Table of Contents

- [go-storage](#go-storage)
  - [📚 Table of Contents](#-table-of-contents)
  - [🍴 About this fork](#-about-this-fork)
  - [🎯 Vision](#-vision)
  - [✅ Goals](#-goals)
  - [📖 Documentation](#-documentation)
    - [🗂️ `docs/README/` — Project documents](#️-docsreadme--project-documents)
    - [🔌 Connection strings](#-connection-strings)
    - [📦 `docs/README/services/` — Backend documentation](#-docsreadmeservices--backend-documentation)
    - [🧠 `docs/rfcs/` — Request for Comments](#-docsrfcs--request-for-comments)
    - [📐 `docs/spec/` — Specifications](#-docsspec--specifications)
  - [🛠️ Makefile](#️-makefile)
    - [🏠 Root Makefile](#-root-makefile)
    - [🧩 Submodule Makefiles](#-submodule-makefiles)
  - [✨ Features](#-features)
    - [🌐 Widely native services support](#-widely-native-services-support)
    - [🧱 Complete and easily extensible interface](#-complete-and-easily-extensible-interface)
      - [Basic operations](#basic-operations)
      - [Extended operations](#extended-operations)
      - [Large file manipulation](#large-file-manipulation)
    - [🧾 Comprehensive metadata](#-comprehensive-metadata)
    - [🔒 Strong Typing Everywhere](#-strong-typing-everywhere)
    - [🔐 Server-Side Encrypt](#-server-side-encrypt)
  - [⚖️ License](#️-license)


## 🍴 About this fork

The [original project](https://github.com/beyondstorage/go-storage) seems to be [dead](https://github.com/beyondstorage/go-storage/issues/1382) and [broken](https://github.com/beyondstorage/go-storage/issues/1263). My changes are listed in the [CHANGELOG.md](docs/README/CHANGELOG.md) file.

## 🎯 Vision

Write once, run on every storage service.

## ✅ Goals

- Vendor agnostic
- Production ready
- High performance

## 📖 Documentation

> **Want to contribute?** See [Help wanted](docs/README/CONTRIBUTING.md#help-wanted) for specific tests you can run with existing service access or help reproduce locally.

### 🗂️ `docs/README/` — Project documents

| File | Description |
|------|-------------|
| [ARCHITECTURE.md](docs/README/ARCHITECTURE.md) | Detailed architecture overview: package structure, interfaces, code generation pipeline, pair system, iterator pattern, and how to implement a new service. **Recommended reading before contributing.** |
| [CONNECTION.md](docs/README/CONNECTION.md) | How to initialize any backend from a connection string using `NewStoragerFromString`. Includes the connection string format reference and ready-to-run examples for S3, local filesystem (`fs`), and Alibaba Cloud OSS. |
| [CONTRIBUTING.md](docs/README/CONTRIBUTING.md) | Contribution guidelines: how to report bugs, submit patches, implement new services, or propose API changes. |
| [TAGS_AND_SUBMODULES.md](docs/README/TAGS_AND_SUBMODULES.md) | How to create and push Go module tags for sub-modules in this monorepo. |
| [CHANGELOG.md](docs/README/CHANGELOG.md) | History of changes and releases. |
| [CODE_OF_CONDUCT.md](docs/README/CODE_OF_CONDUCT.md) | Community code of conduct. |

### 🔌 Connection strings

Any backend can be initialized from a single URL-like string, making it easy to configure storage at runtime from environment variables or configuration files:

```go
import (
    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/s3/v3"  // blank-import registers the backend
)

store, err := services.NewStoragerFromString(
    "s3://my-bucket/prefix/?credential=hmac:ACCESS:SECRET&location=us-east-1",
)
```

The general format is:

```
<type>://<name><work_dir>[?key=value&...]
```

See [CONNECTION.md](docs/README/CONNECTION.md) for the full reference, including examples for **S3**, **local filesystem (`fs`)**, and **Alibaba Cloud OSS**.

### 📦 `docs/README/services/` — Backend documentation

Each storage backend has its own reference page covering installation, configuration pairs, supported interfaces, and usage examples.

| Service | Description | Docs | Status |
|---------|-------------|------|--------|
| [azblob](services/azblob/) | [Azure Blob Storage](https://docs.microsoft.com/en-us/azure/storage/blobs/) | [docs](docs/README/services/azblob.md) | Beta |
| [azfile](services/azfile/) | [Azure File Storage](https://azure.microsoft.com/en-us/products/storage/files/) | [docs](docs/README/services/azfile.md) | Beta |
| [bos](services/bos/) | [Baidu Object Storage](https://cloud.baidu.com/product/bos.html) | [docs](docs/README/services/bos.md) | Beta |
| [cos](services/cos/) | [Tencent Cloud Object Storage](https://cloud.tencent.com/product/cos) | [docs](docs/README/services/cos.md) | Beta |
| [dropbox](services/dropbox/) | [Dropbox](https://www.dropbox.com) | [docs](docs/README/services/dropbox.md) | Beta |
| [fs](services/fs/) | Local file system | [docs](docs/README/services/fs.md) | Stable |
| [ftp](services/ftp/) | FTP | [docs](docs/README/services/ftp.md) | Stable |
| [gcs](services/gcs/) | [Google Cloud Storage](https://cloud.google.com/storage/) | [docs](docs/README/services/gcs.md) | Beta |
| [gdrive](services/gdrive/) | [Google Drive](https://www.google.com/drive/) | [docs](docs/README/services/gdrive.md) | Beta |
| [ipfs](services/ipfs/) | [InterPlanetary File System](https://ipfs.io) | [docs](docs/README/services/ipfs.md) | Stable |
| [kodo](services/kodo/) | [Qiniu Kodo](https://www.qiniu.com/products/kodo) | [docs](docs/README/services/kodo.md) | Beta |
| [memory](services/memory/) | In-memory storage (testing / ephemeral data) | [docs](docs/README/services/memory.md) | Stable |
| [minio](services/minio/) | [MinIO](https://min.io) | [docs](docs/README/services/minio.md) | Stable |
| [obs](services/obs/) | [Huawei Object Storage Service](https://www.huaweicloud.com/product/obs.html) | [docs](docs/README/services/obs.md) | Beta |
| [ocios](services/ocios/) | [Oracle Cloud Infrastructure Object Storage](https://www.oracle.com/cloud/storage/object-storage/) | [docs](docs/README/services/ocios.md) | Beta |
| [oss](services/oss/) | [Aliyun Object Storage Service](https://www.aliyun.com/product/oss) | [docs](docs/README/services/oss.md) | Beta |
| [qingstor](services/qingstor/) | [QingStor Object Storage](https://www.qingcloud.com/products/qingstor/) | [docs](docs/README/services/qingstor.md) | Beta |
| [s3](services/s3/) | [Amazon S3](https://aws.amazon.com/s3/) (and S3-compatible services) | [docs](docs/README/services/s3.md) | Beta |
| [cephfs](services/cephfs/) | [Ceph Filesystem](https://docs.ceph.com/en/latest/cephfs/) | [docs](docs/README/services/cephfs.md) | Stable |
| [hdfs](services/hdfs/) | [Hadoop Distributed File System](https://hadoop.apache.org/docs/stable/hadoop-project-dist/hadoop-hdfs/HdfsDesign.html) | [docs](docs/README/services/hdfs.md) | Stable |
| [tar](services/tar/) | TAR archive files | [docs](docs/README/services/tar.md) | Stable |
| [us3](services/us3/) | [UCloud Object Storage](https://www.ucloud.cn/site/product/ufile.html) | [docs](docs/README/services/us3.md) | Beta |
| [uss](services/uss/) | [UPYUN Storage Service](https://www.upyun.com/products/file-storage) | [docs](docs/README/services/uss.md) | Beta |
| [onedrive](services/onedrive/) | [Microsoft OneDrive](https://www.microsoft.com/en-ww/microsoft-365/onedrive/online-cloud-storage) | [docs](docs/README/services/onedrive.md) | Beta |
| [storj](services/storj/) | [Storj Decentralized Cloud Storage](https://www.storj.io/) | [docs](docs/README/services/storj.md) | Stable |
| [webdav](services/webdav/) | [WebDAV](http://www.webdav.org/) | [docs](docs/README/services/webdav.md) | Stable |
| [zip](services/zip/) | ZIP archive files | [docs](docs/README/services/zip.md) | Stable |

**Status legend:**
- **Stable**: the tests passed against the real service, its own server software or a local backend, and they cover every enabled operation.
- **Beta**: the basic operations are tested, but only against an emulator or a simulation, or some checks are pending.
- **Alpha**: some basic operations have no test yet.

See [SERVICE-STATUS.md](docs/README/SERVICE-STATUS.md) for the rules, the evidence for each service and its restrictions.

### 🧠 `docs/rfcs/` — Request for Comments

Design decision records covering the evolution of the library. Each RFC is numbered and describes the motivation, proposal, and rationale behind a change. Notable examples:

| RFC | Topic |
|-----|-------|
| [RFC-1](docs/rfcs/1-unify-storager-behavior.md) | Unify Storager behavior |
| [RFC-11](docs/rfcs/11-error-handling.md) | Error handling design |
| [RFC-25](docs/rfcs/25-object-mode.md) | Object mode bitflags |
| [RFC-48](docs/rfcs/48-service-registry.md) | Service registry pattern |
| [RFC-700](docs/rfcs/700-config-features-and-defaultpairs-via-connection-string.md) | Connection string configuration |
| [RFC-840](docs/rfcs/840-convert-to-monorepo.md) | Conversion to monorepo |
| [RFC-970](docs/rfcs/970-service-factory.md) | Service factory design |

The full list of RFCs is in [`docs/rfcs/`](docs/rfcs/).

### 📐 `docs/spec/` — Specifications

Behavioral specifications that services must conform to:

| File | Description |
|------|-------------|
| [spec/1-error-handling.md](docs/spec/1-error-handling.md) | Error handling specification |
| [spec/2-proposal.md](docs/spec/2-proposal.md) | Proposal process specification |

## 🛠️ Makefile

### 🏠 Root Makefile

The root [Makefile](Makefile) provides the following targets:

| Target | Description |
|--------|-------------|
| `make help` | Lists available targets with a short description. |
| `make check` | Runs static analysis (alias for `vet`). |
| `make vet` | Runs `go vet ./...` to report suspicious constructs. |
| `make format` | Formats all Go source files in-place with `gofmt`. |
| `make generate` | Runs `go generate ./...` to regenerate all code-generated files, then formats them. |
| `make build` | Full build for the current module: runs `tidy`, `generate`, `format`, `check`, and `go build ./...`. |
| `make build-all` | Iterates over every `go.mod` in the monorepo and runs `make build` in each sub-module directory. |
| `make test` | Runs the unit test suite with race detection and produces `coverage.txt` and `coverage.html` reports. |
| `make test-all` | Iterates over every `go.mod` in the monorepo and runs `make test` in each sub-module directory. |
| `make test-report` | Builds and tests every module and lists failures, skipped tests with their reasons, and the operations that ran. Use `MODULES="services/fs services/tar"` to choose modules. |
| `make tidy` | Runs `go mod tidy` and `go mod verify` for the current module. |
| `make tidy-all` | Iterates over every `go.mod` in the monorepo and runs `make tidy` in each sub-module directory. |
| `make latest-tags` | Shows the highest git tag published for each Go module in the monorepo, or `(no tags)` if none exist yet. |
| `make next-tag-service SERVICE=<name>` | Creates the next tag for `services/<name>` locally (e.g. `make next-tag-service SERVICE=oss` after `services/oss/v3.0.8` creates `services/oss/v3.0.9`). All `next-tag*` targets accept `BUMP=minor`; the default is `patch`. |
| `make push-tag-service SERVICE=<name>` | Pushes the latest `services/<name>` tag to `origin`. |
| `make next-tag-credential` | Creates the next tag for the `credential` module locally. |
| `make push-tag-credential` | Pushes the latest `credential` tag to `origin`. |
| `make next-tag-endpoint` | Creates the next tag for the `endpoint` module locally. |
| `make push-tag-endpoint` | Pushes the latest `endpoint` tag to `origin`. |
| `make next-tag` | Creates the next tag for the root module locally. |
| `make push-next-tag` | Pushes the latest root tag to `origin`. |
| `make clean` | Deletes all `generated.go` files across the repository. |

### 🧩 Submodule Makefiles

Each sub-module under [`credential/`](credential/), [`endpoint/`](endpoint/), and [`services/`](services/) has its own `Makefile` with these targets:

| Target | Description |
|--------|-------------|
| `make help` | Lists available targets with a short description. |
| `make check` | Runs static analysis (alias for `vet`). |
| `make vet` | Runs `go vet ./...` to report suspicious constructs. |
| `make format` | Formats all Go source files in-place with `go fmt`. |
| `make generate` | Runs `go generate ./...` and formats the result. |
| `make build` | Runs `tidy`, `generate`, `check`, and `go build ./...`. |
| `make test` | Runs the unit test suite with race detection and coverage reports. |
| `make integration_test` | Runs integration tests under `./tests`. |
| `make tidy` | Runs `go mod tidy` and `go mod verify`. |
| `make clean` | Deletes all `generated.go` files in the sub-module. |
| `make release-next` | Creates the next tag of the sub-module and pushes it to `origin`, like `next-tag-service` and `push-tag-service`. Accepts `BUMP=minor`. |

## ✨ Features

### 🌐 Widely native services support

All services live in this monorepo under [`services/`](services/). Each service is an independent Go module so you only pay the dependency cost for the backends you actually use. The full list with links to each service's source directory and reference documentation is in the [Backend documentation](#-docsreadmeservices--backend-documentation) section above.

### 🧱 Complete and easily extensible interface

#### Basic operations

- Metadata: get `Storager` metadata
```go
meta := store.Metadata()
workDir := meta.GetWorkDir()
maximum, ok := meta.GetWriteSizeMaximum() // Largest size accepted by Write, if known
```
- Read: read `Object` content
```go
// Read 2048 byte at the offset 1024 into the io.Writer.
n, err := store.Read("path", w, pairs.WithOffset(1024), pairs.WithSize(2048))
```
- Write: write content into `Object`
```go
// Write 2048 byte from io.Reader
n, err := store.Write("path", r, 2048)
```
- Stat: get `Object` metadata or check existences
```go
o, err := store.Stat("path")
if errors.Is(err, services.ErrObjectNotExist) {
	return nil // The object does not exist.
}
if err != nil {
	return err
}
length, ok := o.GetContentLength() // get the object content length.
```
- Delete: delete an `Object`
```go
err := store.Delete("path") // Delete the object "path"
```
- List: list `Object` in given prefix or dir
```go
it, err := store.List("path")
if err != nil {
	return err
}
for {
	o, err := it.Next()
	if errors.Is(err, types.IterateDone) {
		break // The list is over.
	}
	if err != nil {
		return err
	}
	fmt.Println(o.Path)
}
```

#### Extended operations

Not every provider supports these operations. Check the matching flag in
`store.Features()` first, or handle `types.ErrNotImplemented`. All methods
belong to `types.Storager`, so no type assertion is needed.

- Copy: copy a `Object` inside storager
```go
err := store.Copy(src, dst) // Copy an object from src to dst.
```
- Move: move a `Object` inside storager
```go
err := store.Move(src, dst) // Move an object from src to dst.
```
- Dir: Dir `Object` support
```go
o, err := store.CreateDir("path") // Create a dir object.
```

#### HTTP read requests

[S3](docs/README/services/s3.md#signed-requests), [OSS](docs/README/services/oss.md#signed-requests)
and [QingStor](docs/README/services/qingstor.md#signed-requests) can sign a GET
request for temporary access to an object. Signing leaves the object's access
policy unchanged. Keep the full request private and preserve its headers when
sending it with `http.Client.Do`.

```go
func readRequest(store types.Storager, path string) (*http.Request, error) {
    if !store.Features().QuerySignHTTPRead {
        return nil, types.ErrNotImplemented
    }
    return store.QuerySignHTTPRead(path, 5*time.Minute)
}
```

The feature flag indicates that the adapter can build a request. Check the
provider's access rules before relying on expiration. In particular,
[IPFS](docs/README/services/ipfs.md#public-gateway-reads) returns a public
gateway URL for the CID and ignores the duration. The API has no portable
method for publishing an object at a public URL.

#### Large file manipulation

- Multipart: allow doing multipart uploads
```go
func upload(store types.Storager, r io.Reader) error {
    if !store.Features().CreateMultipart {
        return types.ErrNotImplemented
    }
    o, err := store.CreateMultipart("path")
    if err != nil {
        return err
    }
    // Write 1024 bytes from io.Reader as the first part. Indexes start at 0.
    _, part, err := store.WriteMultipart(o, r, 1024, 0)
    if err != nil {
        return err
    }
    return store.CompleteMultipart(o, []*types.Part{part})
}
```
- Append: allow appending to an object
```go
func appendTo(store types.Storager, r io.Reader) error {
    if !store.Features().CreateAppend {
        return types.ErrNotImplemented
    }
    o, err := store.CreateAppend("path")
    if err != nil {
        return err
    }
    // Write 1024 bytes from io.Reader.
    if _, err = store.WriteAppend(o, r, 1024); err != nil {
        return err
    }
    return store.CommitAppend(o)
}
```
- [Block blobs](docs/README/services/azblob.md#block-blobs) let you stage blocks by ID and publish them in a chosen order. Check the corresponding flags in `store.Features()` before using these optional methods.

```go
func publish(store types.Storager, r io.Reader) error {
    o, err := store.CreateBlock("report")
    if err != nil {
        return err
    }
    if _, err = store.WriteBlock(o, r, 1024, "0001"); err != nil {
        return err
    }
    return store.CombineBlock(o, []string{"0001"})
}
```

- [Page blobs](docs/README/services/azblob.md#page-blobs) support random writes. On Azure Blob, set the capacity in bytes when creating the blob and align writes to 512 bytes.

```go
func writeRange(store types.Storager, r io.Reader) error {
    o, err := store.CreatePage("disk", pairs.WithSize(4096))
    if err != nil {
        return err
    }
    _, err = store.WritePage(o, r, 1024, 2048)
    return err
}
```

### 🧾 Comprehensive metadata

Global object metadata

- `id`: unique key in service
- `name`: relative path towards service's work dir
- `mode`: object mode can be a combination of `read`, `dir`, `part` and [more](https://github.com/rgglez/go-storage/blob/master/types/object.go#L11)
- `etag`: entity tag as defined in [rfc2616](https://tools.ietf.org/html/rfc2616#section-14.19)
- `content-length`: object's content size.
- `content-md5`: md5 digest as defined in [rfc2616](https://tools.ietf.org/html/rfc2616#section-14.15)
- `content-type`: media type as defined in [rfc2616](https://tools.ietf.org/html/rfc2616#section-14.17)
- `last-modified`: object's last updated time.

System object metadata

Service system object metadata like `storage-class` and so on.

```go
o, err := store.Stat("path")

// Get service system metadata via API provides by go-service-s3.
om := s3.GetObjectSystemMetadata(o)
_ = om.StorageClass // this object's storage class
_ = om.ServerSideEncryptionCustomerAlgorithm // this object's sse algorithm
```

### 🔒 Strong Typing Everywhere

Self maintained codegen ([`definitions/`](definitions/)) helps to generate all our APIs, pairs and metadata.

Generated pairs which can be used as API optional arguments.

```go
func WithContentMd5(v string) types.Pair {
    return types.Pair{
        Key:   "content_md5",
        Value: v,
    }
}
```

Generated object metadata which can be used to get content md5 from object.

```go ignore
func (o *Object) GetContentMd5() (string, bool) {
    o.stat()

    if o.bit&objectIndexContentMd5 != 0 {
        return o.contentMd5, true
    }

    return "", false
}
```

### 🔐 Server-side encryption

Use [operation defaults](docs/README/ARCHITECTURE.md#44-default-pairs) to
supply the same customer-provided key for S3 reads and writes. This example
takes a 32-byte key and an HMAC credential from the caller.

```go
func NewS3SseC(credential, bucket, region string, key []byte) (types.Storager, error) {
    encryption := []types.Pair{
        s3.WithServerSideEncryptionCustomerAlgorithm(s3.ServerSideEncryptionAes256),
        s3.WithServerSideEncryptionCustomerKey(key),
    }
    return s3.NewStorager(
        pairs.WithCredential(credential),
        pairs.WithName(bucket),
        pairs.WithLocation(region),
        s3.WithDefaultStoragePairs(types.DefaultStoragePairs{
            Write: encryption,
            Read:  encryption,
        }),
    )
}
```

Defaults are scoped to the listed operations. To sign a read with the same
key, also set `QuerySignHTTPRead: encryption` in the defaults.

## ⚖️ License

This project is licensed under the [⚖️ Apache License 2.0](LICENSE).

Copyright The go-storage Authors

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.

