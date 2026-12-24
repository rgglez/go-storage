# go-storage: Architecture Overview

> **Module**: `github.com/rgglez/go-storage/v5`
> **Go version**: 1.16+
> **Description**: Unified, vendor-neutral storage library for Go — write once, run against any storage backend.

---

## Table of Contents

1. [Project Overview](#1-project-overview)
2. [Directory Structure](#2-directory-structure)
3. [Core Interfaces (`types/`)](#3-core-interfaces-types)
4. [Pair System (`pairs/`)](#4-pair-system-pairs)
5. [Object and Metadata Model](#5-object-and-metadata-model)
6. [Error Handling](#6-error-handling)
7. [Iterator Pattern](#7-iterator-pattern)
8. [Service Registry and Factory](#8-service-registry-and-factory)
9. [Code Generation Pipeline (`definitions/`)](#9-code-generation-pipeline-definitions)
10. [Implementing a Service](#10-implementing-a-service)
11. [S3 Service — Worked Example](#11-s3-service--worked-example)
12. [Utility Packages (`pkg/`)](#12-utility-packages-pkg)
13. [Module and Dependency Structure](#13-module-and-dependency-structure)
14. [Design Principles](#14-design-principles)
15. [Full Architecture Diagram](#15-full-architecture-diagram)

---

## 1. Project Overview

`go-storage` is a **generative, vendor-agnostic storage abstraction layer**. A user writes code once against a unified interface and can swap storage backends (AWS S3, GCS, Azure Blob, local filesystem, FTP, IPFS, etc.) by changing only the initialization string.

It is a maintained fork of the original [BeyondStorage/go-storage](https://github.com/beyondstorage/go-storage) project.

All **27** service backends live in [`services/`](../../services/) as independent Go modules. **Supported service tiers:**

| Tier | Services |
|------|----------|
| Stable (11) | cephfs, fs, ftp, hdfs, ipfs, memory, minio, storj, tar, webdav, zip |
| Beta (16) | azblob, azfile, bos, cos, dropbox, gcs, gdrive, kodo, obs, ocios, onedrive, oss, qingstor, s3, us3, uss |
| Alpha (0) | None |

The rules and the evidence for each service are in [SERVICE-STATUS.md](SERVICE-STATUS.md).

---

## 2. Directory Structure

```
go-storage/
├── types/                      # Core interfaces, object model, generated types
│   ├── operation.generated.go  # Servicer & Storager interfaces (generated)
│   ├── object.go               # Object struct and ObjectMode bitflags
│   ├── object.generated.go     # Object metadata getters/setters (generated)
│   ├── iterator.generated.go   # Iterator types (generated)
│   ├── info.generated.go       # StorageMeta and StorageFeatures (generated)
│   └── error.go                # Core error types
│
├── pairs/                      # Type-safe option/configuration pairs
│   └── generated.go            # WithXxx() pair constructors (generated)
│
├── definitions/                # Code generation specifications and generators
│   ├── operations.go           # Operation definitions (hand-maintained)
│   ├── pairs.go                # Global pair definitions (hand-maintained)
│   ├── infos.go                # Metadata field definitions (hand-maintained)
│   ├── features.go             # Feature flag definitions
│   ├── gen_service.go          # Generator: service-specific code
│   ├── gen_op.go               # Generator: Servicer/Storager interfaces
│   ├── gen_pair.go             # Generator: pair constructors
│   ├── gen_iterator.go         # Generator: iterator types
│   ├── gen_info.go             # Generator: StorageMeta types
│   └── namespace.generated.go  # Namespace utilities (generated)
│
├── services/                   # Storage backend implementations (27 services)
│   ├── s3/                     # AWS S3
│   ├── gcs/                    # Google Cloud Storage
│   ├── azblob/                 # Azure Blob Storage
│   ├── fs/                     # Local filesystem
│   ├── memory/                 # In-memory (testing/ephemeral)
│   ├── ftp/                    # FTP
│   ├── hdfs/                   # Hadoop Distributed File System
│   ├── qingstor/               # QingStor Object Storage
│   ├── ...                     # 19 other services
│   ├── factory.go              # Factory interface & service registry
│   ├── new.go                  # NewStorager / NewServicer / connection string parsing
│   └── error.go                # Common service errors
│
├── pkg/                        # Shared utility packages
│   ├── iowrap/                 # I/O decorators and callbacks
│   ├── httpclient/             # HTTP client helpers
│   ├── fswrap/                 # Filesystem wrappers
│   ├── headers/                # HTTP header utilities
│   └── randbytes/              # Random byte generation
│
├── credential/                 # Credential parsing and representation
├── endpoint/                   # Endpoint/URL parsing
├── internal/cmd/definitions/   # go generate entry point for the whole module
├── docs/                       # RFCs and specification documents
└── go.mod                      # Single module for the core library
```

> **Multi-module note**: Each service under `services/<name>/` has its **own `go.mod`**, allowing independent versioning and avoiding transitive dependencies on cloud SDKs for users who only need one backend.

---

## 3. Core Interfaces (`types/`)

All interfaces are defined (and mostly generated) in `types/`.

### 3.1 `Storager`

The primary interface for object-level operations. All storage backends implement this.

```go ignore
type Storager interface {
    String() string
    Features() StorageFeatures

    // Basic operations
    Read(path string, w io.Writer, pairs ...Pair) (n int64, err error)
    ReadWithContext(ctx context.Context, path string, w io.Writer, pairs ...Pair) (n int64, err error)

    Write(path string, r io.Reader, size int64, pairs ...Pair) (n int64, err error)
    WriteWithContext(ctx context.Context, path string, r io.Reader, size int64, pairs ...Pair) (n int64, err error)

    Stat(path string, pairs ...Pair) (o *Object, err error)
    StatWithContext(ctx context.Context, path string, pairs ...Pair) (o *Object, err error)

    Delete(path string, pairs ...Pair) (err error)
    DeleteWithContext(ctx context.Context, path string, pairs ...Pair) (err error)

    List(path string, pairs ...Pair) (oi *ObjectIterator, err error)
    ListWithContext(ctx context.Context, path string, pairs ...Pair) (oi *ObjectIterator, err error)

    // Extended (capability-gated)
    Copy(src, dst string, pairs ...Pair) error
    Move(src, dst string, pairs ...Pair) error
    CreateDir(path string, pairs ...Pair) (*Object, error)
    CreateLink(path, target string, pairs ...Pair) (*Object, error)

    // Multipart upload
    CreateMultipart(path string, pairs ...Pair) (*Object, error)
    WriteMultipart(o *Object, r io.Reader, size int64, index int, pairs ...Pair) (n int64, part *Part, err error)
    CompleteMultipart(o *Object, parts []*Part, pairs ...Pair) error
    ListMultipart(o *Object, pairs ...Pair) (*PartIterator, error)

    // Append mode
    CreateAppend(path string, pairs ...Pair) (*Object, error)
    WriteAppend(o *Object, r io.Reader, size int64, pairs ...Pair) (n int64, err error)
    CommitAppend(o *Object, pairs ...Pair) error

    // Pre-signed URLs
    QuerySignHTTPRead(path string, expire time.Duration, pairs ...Pair) (req *http.Request, err error)
    QuerySignHTTPWrite(path string, size int64, expire time.Duration, pairs ...Pair) (req *http.Request, err error)
    // ...
}
```

Each operation has both a synchronous and a `WithContext` variant. Services only need to implement the methods they advertise in their `Features()` — unimplemented methods are covered by the embedded `UnimplementedStorager` struct that returns `ErrNotImplemented`.

### 3.2 `Servicer`

Manages containers (buckets, file shares, etc.) within an account.

```go ignore
type Servicer interface {
    String() string
    Features() ServiceFeatures

    Create(name string, pairs ...Pair) (store Storager, err error)
    Delete(name string, pairs ...Pair) error
    Get(name string, pairs ...Pair) (store Storager, err error)
    List(pairs ...Pair) (sti *StoragerIterator, err error)
    // ...WithContext variants for each
}
```

### 3.3 `Factory`

Decouples service initialization from usage. Registered per backend type.

```go ignore
type Factory interface {
    FromString(conn string) error
    FromMap(m map[string]interface{}) error
    WithPairs(ps ...types.Pair) error
    NewServicer() (types.Servicer, error)
    NewStorager() (types.Storager, error)
}
```

If a provider declares no service operations, `NewServicer()` returns a nil
interface and a `services.InitError` that matches `types.ErrNotImplemented`
through `errors.Is`. This applies to pairs, maps and connection strings.
Applications that only access objects can call `NewStorager()` directly.
For example, FS supports storage operations without a service client.

### 3.4 `StorageFeatures` and `ServiceFeatures`

Bitfield structs that describe which operations a backend supports. Callers can query capabilities before attempting an operation:

```go
features := store.Features()
if features.Copy {
    err = store.Copy(src, dst)
} else {
    // fallback: read + write
}
```

The "Supported Interfaces" table of each [provider page](services/) is generated
from the same metadata. Its rows group related operations under the names of
the [deprecated interfaces](../../types/operation.deprecated.go). Do not use a
type assertion to detect support. For example, S3 supports multipart uploads
but does not satisfy `types.Multiparter`. Check `Features()` and call the method
on the `Storager`.

- `Partial` means that only the listed operations are available. Groups without
  any enabled operation are omitted.
- ``With `pairs.WithEnableVirtualDir()` `` means that the provider emulates
  directories only when that option is set. Without it, `CreateDir` returns an
  error. `pairs.WithEnableVirtualLink()` works differently: without it,
  `CreateLink` stores an object but does not report it as a link.

After changing `meta.go`, run this command from the repository root:

```bash
go run ./internal/cmd/audit -docs
```

`TestPublishedCapabilities` fails if a table or the
[API matrix](API-MATRIX.csv) no longer matches the metadata.

### 3.5 Append Lifecycle

Call `CreateAppend`, then `WriteAppend` as often as needed, then `CommitAppend`.
Always commit, including when nothing was written: only the commit makes the
object available on every service.

A service may implement `CommitAppend` without doing any work only if:

1. `CreateAppend` stores a readable empty object.
2. Every successful `WriteAppend` is readable before the call returns.
3. `WriteAppend` advances the object's append offset, and reports any write
   error itself, because the commit cannot report it later.

[`TestImmediateAppender`](../../tests/appender.go) checks the first two
conditions and the offset. A service that fails them must finish the work in
`CommitAppend`.

| Service | Work done by `CommitAppend` |
|---|---|
| `azblob`, `fs`, `memory`, `oss`, `qingstor` | None. It does not check the object or change its mode. |
| `bos` | Sends nothing. Marks the local object as readable and no longer appendable. |
| `azfile` | Checks the remote length and ETag, then ends the session. |
| `cephfs` | Syncs the file to storage, then ends the session. |
| `cos` | Stores an empty object if nothing was appended. Otherwise none. |
| `dropbox` | Finishes the upload session. The file does not exist at its path until then. |

A no-op commit does not seal the object or add durability. In particular, `fs`
does not call `fsync`, so a system crash can lose data that was already readable.

### 3.6 Interceptors

[`types.Interceptor`](../../types/interceptor.go) is a helper for application
code, for example to log or time operations. Services never run interceptors, and
no pair configures them. Call one around each operation:

```go
intercept := types.ChainInterceptor(logging, metrics)

done := intercept(ctx, "read")
n, err := store.ReadWithContext(ctx, path, w)
done(err)
```

`logging` starts first and finishes last. Overlapping calls keep separate
callbacks, but each interceptor must protect any state it shares between calls.
`List` returns before the pages are fetched, so an interceptor around it does
not see errors returned later by the iterator.

---

## 4. Pair System (`pairs/`)

Pairs are the mechanism for passing **optional, typed arguments** to any operation. They replace configuration structs while preserving type safety.

### 4.1 Core Type

```go
// types/pair.go
type Pair struct {
    Key   string
    Value interface{}
}
```

### 4.2 Generated Constructors (`pairs/generated.go`)

The code generator produces a typed constructor for every defined pair:

```go
func WithContentType(v string) types.Pair {
    return types.Pair{Key: "content_type", Value: v}
}

func WithOffset(v int64) types.Pair {
    return types.Pair{Key: "offset", Value: v}
}

func WithSize(v int64) types.Pair {
    return types.Pair{Key: "size", Value: v}
}

func WithIoCallback(v func([]byte)) types.Pair {
    return types.Pair{Key: "io_callback", Value: v}
}
```

### 4.3 Usage

```go
n, err := store.Read(
    "data/report.pdf",
    w,
    pairs.WithOffset(1024),
    pairs.WithSize(4096),
    pairs.WithIoCallback(func(bs []byte) { log.Printf("read %d bytes", len(bs)) }),
)
```

### 4.4 Default Pairs

Use `pairs.WithDefaultServicePairs(types.DefaultServicePairs{...})` for
service operations and `pairs.WithDefaultStoragePairs(types.DefaultStoragePairs{...})`
for storage operations. Provider packages expose the same helpers. A service
retains storage defaults for the storage instances it creates. Service and
storage operations with the same name have independent defaults.

```go
func newStore(credential, bucket, keyID string) (types.Storager, error) {
    return services.NewStorager(s3.Type,
        pairs.WithCredential(credential),
        pairs.WithName(bucket),
        pairs.WithLocation("us-east-1"),
        s3.WithDefaultStorageClass("STANDARD_IA"),
        pairs.WithDefaultStoragePairs(types.DefaultStoragePairs{
            Write: []types.Pair{
                s3.WithStorageClass("STANDARD"),
                s3.WithServerSideEncryption(s3.ServerSideEncryptionAwsKms),
                s3.WithServerSideEncryptionAwsKmsKeyID(keyID),
            },
        }),
    )
}
```

For each key, an operation uses the first matching pair in this order.

1. Pairs passed to the operation, including explicit zero values.
2. Defaults for that operation, such as the `Write` slice above.
3. Factory options such as `default_storage_class` for operations that declare the pair.

In the example, `Write` uses `STANDARD` unless the caller supplies a class.
`QuerySignHTTPWrite` uses `STANDARD_IA` and has its own encryption settings.
Each operation validates the options it receives. An option with an incorrect
Go type returns `ErrRestrictionDissatisfied` on operations that return errors.
Local methods without an error result retain their existing behavior.

A map accepts `default_service_pairs` and `default_storage_pairs` as the
corresponding `types` structs. Reassigning either group replaces that group.
The factory copies the slices and binary values. Callbacks retain their identity.
Use pairs or maps for these groups and callbacks. A connection string can set
[scalar defaults](CONNECTION.md#special-query-parameter-prefixes).

---

## 5. Object and Metadata Model

### 5.1 `Object` Struct

```go ignore
type Object struct {
    client Storager      // Back-reference for lazy stat() calls
    ID     string        // Service-specific unique identifier
    Path   string        // Logical path
    Mode   ObjectMode    // Type bitflags

    // Metadata fields (private, accessed via getters)
    contentLength int64
    contentMd5    string
    contentType   string
    etag          string
    lastModified  time.Time
    linkTarget    string
    multipartID   string
    // ...

    systemMetadata interface{}  // Service-specific extended metadata

    // Lazy-loading state (atomic)
    done uint32
    m    sync.Mutex
    bit  uint64          // Bitfield: which fields have been set
}
```

### 5.2 `ObjectMode` Bitflags

```go ignore
const (
    ModeDir    ObjectMode = 1 << iota  // Is a directory / prefix
    ModeRead                           // Is a readable object
    ModeLink                           // Is a symbolic link
    ModePart                           // Is an in-progress multipart upload
    ModeBlock                          // Is a block-structured object
    ModePage                           // Is a page-structured object
    ModeAppend                         // Is an appendable object
)
```

### 5.3 Lazy Metadata Loading

Metadata is loaded **at most once** per `Object`, on first access, using `sync/atomic`:

```go ignore
func (o *Object) GetContentLength() (int64, bool) {
    o.stat()
    if o.bit & bitContentLength == 0 {
        return 0, false
    }
    return o.contentLength, true
}

func (o *Object) stat() {
    if atomic.LoadUint32(&o.done) == 0 {
        o.statSlow()
    }
}

func (o *Object) statSlow() {
    o.m.Lock()
    defer o.m.Unlock()
    // Stat runs once, even if it fails.
    defer atomic.StoreUint32(&o.done, 1)

    ob, err := o.client.Stat(o.Path)
    if err != nil {
        return
    }
    o.clone(ob)
}
```

This pattern means listing operations can return lightweight `Object` instances; full metadata is only fetched if the caller actually reads it.

### 5.4 Metadata Accessors (Generated)

```go ignore
// Optional getter — returns zero value + false if not set
func (o *Object) GetContentType() (string, bool)
func (o *Object) GetLastModified() (time.Time, bool)

// Must getter — panics if not set (use when you know the field exists)
func (o *Object) MustGetContentLength() int64

// Setter — marks the bitfield
func (o *Object) SetContentType(v string) *Object
```

### 5.5 System Metadata

Service-specific metadata (e.g., S3 SSE details, storage class) is stored in the `systemMetadata interface{}` field. Each service generates typed accessors:

```go ignore
// services/s3/generated.go
type ObjectSystemMetadata struct {
    StorageClass                         string
    ServerSideEncryption                 string
    ServerSideEncryptionAwsKmsKeyID      string
    ServerSideEncryptionBucketKeyEnabled bool
    // ...
}

func GetObjectSystemMetadata(o *types.Object) ObjectSystemMetadata
```

---

## 6. Error Handling

### 6.1 Core Types

```go ignore
// types/error.go
type OperationError struct {
    op  string
    err error
}

func (oe OperationError) Error() string
func (oe OperationError) Unwrap() error
func (oe OperationError) IsInternalError()
```

### 6.2 Sentinel Errors

| Error | Meaning |
|-------|---------|
| `types.ErrNotImplemented` | The provider does not support the operation. |
| `types.IterateDone` | The iterator has no more items. This is not a failure. |
| `services.ErrServiceNotRegistered` | The provider package was not imported. |
| `services.ErrObjectNotExist` | The object does not exist. |
| `services.ErrPermissionDenied` | The provider denied access. |

Compare them with `errors.Is`, because operations return them wrapped.

### 6.3 Service-Specific Errors

Each service maps SDK-native errors to standard `go-storage` error codes. The adapter also records the operation and path:

```go ignore
// services/s3/utils.go (shortened)
func formatError(err error) error {
    e := &smithy.GenericAPIError{}
    if errors.As(err, &e) {
        switch e.Code {
        case "NoSuchKey", "NotFound":
            return fmt.Errorf("%w: %v", services.ErrObjectNotExist, err)
        case "AccessDenied":
            return fmt.Errorf("%w: %v", services.ErrPermissionDenied, err)
        }
    }
    return fmt.Errorf("%w: %v", services.ErrUnexpected, err)
}

func (s *Storage) formatError(op string, err error, path ...string) error {
    if err == nil {
        return nil
    }
    return services.StorageError{Op: op, Err: formatError(err), Storager: s, Path: path}
}
```

---

## 7. Iterator Pattern

Iterators provide **uniform, lazy, paginated** access to lists of objects, storages, parts, or blocks, regardless of the backend's native pagination API.

### 7.1 Interface

```go ignore
type NextObjectFunc func(ctx context.Context, page *ObjectPage) error

type ObjectIterator struct {
    ctx   context.Context
    next  NextObjectFunc
    index int
    done  bool
    o     ObjectPage
}

type ObjectPage struct {
    Status Continuable
    Data   []*Object
}

func (it *ObjectIterator) Next() (object *Object, err error)
```

`Next()` returns the next object and fetches another page when the buffer is exhausted. Check `errors.Is(err, types.IterateDone)` to detect the end of a listing.

### 7.2 `Continuable` Interface

All four iterator types implement `Continuable`.

```go
type Continuable interface {
    ContinuationToken() string
}
```

After processing an object, save `it.ContinuationToken()` only if it is nonempty.
To resume **after** that object, repeat the same `List` call with the same path
and mode and add `pairs.WithContinuationToken(token)`. Treat the token as opaque.
An empty string means there is no checkpoint at this position. This includes the
initial state, an exhausted iterator, and backends without resume support. Keep the
previous checkpoint until a new one is available or the listing finishes.

| Object listing | When a checkpoint is available | How the listing resumes |
|---|---|---|
| FS, HDFS and CephFS directories, ZIP prefix and directory modes, USS prefix mode | After each object | Scan through the last delivered path, then return the following object. |
| FTP | After each entry with more entries to follow | Read the directory again and skip the number of entries already delivered. |
| OneDrive, USS and Google Drive directories, Azure Files directories and file prefixes | After the last entry on a non-final page | Request the next page with the same directory and filter. |
| Dropbox folders and recursive listings | After the last entry when `has_more` is true | Pass the cursor to `ListFolderContinue`. |
| S3, OSS, OBS, Azure Blob, GCS, COS, QingStor, BOS, Kodo, US3, MinIO and OCI prefix and directory modes | After the last visible entry on a non-final page | Request the next page using the provider's marker. |
| Azure Blob, GCS and USS pending uploads | After the last visible session on a non-final page | Resume the listing of temporary objects and filter out internal entries. |
| S3, OSS, OBS, COS, QingStor, US3 and MinIO pending multipart uploads | After consuming a page with more uploads to follow | Resume using the key and upload ID stored in one token. |
| OCI pending multipart uploads | After the last matching upload on a non-final page | Resume the bucket-wide listing and apply the same prefix filter. |
| Storj directories | After each visible child | Pass the name relative to the directory as the Uplink cursor. |
| Other modes and backends | Never | Start a new listing. Internal pagination markers stay private. |

For the following iterators, repeat the same operation with `pairs.WithContinuationToken(token)`.

| Operation | Providers | When a checkpoint is available |
|---|---|---|
| `ListMultipart` with the same key and upload ID | S3, OSS, OBS, GCS, COS, BOS, Kodo, US3, MinIO, USS and OCI | After the last part on a non-final page. |
| `Servicer.List` | OSS, GCS, Azure Blob, Azure Files and OCI | After the last bucket, container or share on a non-final page. |
| `Servicer.List` | QingStor and US3 | After a page with more buckets according to QingStor's count, or a full US3 page. Keep the region, project and ordering stable. |
| `Servicer.List` | Storj | After each visible bucket. |

Other part, storage and block iterators return an empty string. A Storj cursor or
a US3 bucket offset can lead directly to `types.IterateDone`. Only `Next()` can
confirm that the listing has ended.

Restarting from the previous page boundary may
replay objects processed since that checkpoint. Path and position tokens assume
stable contents and ordering. If a saved path disappears or an FTP position is
invalid, `List` or `Next` returns an error matching `types.ErrInvalidContinuationToken`.
Restart listings that used tokens from the older implementation.

`Next()` skips intermediate empty pages. It returns `io.ErrNoProgress` after
100 consecutive empty pages without an end marker. A final page returned with
`IterateDone` is drained before the iterator signals completion.

### 7.3 Iterator Types (all generated)

| Iterator | Page type | Used for |
|----------|-----------|----------|
| `ObjectIterator` | `ObjectPage` | Listing objects/files |
| `StoragerIterator` | `StoragerPage` | Listing buckets/containers |
| `PartIterator` | `PartPage` | Listing multipart upload parts |
| `BlockIterator` | `BlockPage` | Listing blocks available for combination |

### 7.4 Usage Example

```go
iter, err := store.List("prefix/")
for {
    obj, err := iter.Next()
    if err != nil && errors.Is(err, types.IterateDone) {
        break
    }
    if err != nil {
        return err
    }
    fmt.Println(obj.Path)
}
```

---

## 8. Service Registry and Factory

### 8.1 Registration

At program startup, each service's `init()` function registers itself:

```go ignore
// services/s3/generated.go (generated)
func init() {
    services.RegisterFactory(Type, &Factory{})
}
```

Three maps are maintained in `services/`:

```go ignore
var factoryRegistry    map[string]func() Factory
var servicerFnMap      map[string]NewServicerFunc
var storagerFnMap      map[string]NewStoragerFunc
```

Each lookup creates a fresh factory before applying connection settings or pairs.
`RegisterFactory` takes a shallow snapshot of the prototype during initialization.
For mutable defaults such as maps or pointers, use `RegisterFactoryConstructor`
and allocate them inside the constructor.

### 8.2 Initialization Paths

```go
// From a connection string (most common)
store, err := services.NewStoragerFromString(
    "s3://my-bucket/workdir?force_path_style=true",
    pairs.WithCredential(credential),
)

// From a configuration map, with credentials supplied separately
opts := map[string]interface{}{
    "name":             "my-bucket",
    "work_dir":         "/workdir/",
    "force_path_style": true,
}
store, err = services.NewStoragerFromMap("s3", opts, pairs.WithCredential(credential))

// Two-step via factory (most control)
f, err := services.NewFactory("s3", pairs.WithCredential(credential))
svc, err := f.NewServicer()
store, err = svc.Get("my-bucket")
```

#### Map options and precedence

After importing the provider, call `services.NewFactoryFromMap` to configure a
factory, `services.NewServicerFromMap` to create a service, or
`services.NewStoragerFromMap` to open storage. All three take a provider type,
a `map[string]interface{}`, and optional explicit pairs.

Generated factories accept the exact keys and Go types of their factory options,
including supported `enable_*` and `default_*` options. For example, S3 accepts
a `bool` for `force_path_style`, Kodo expects an `int` for `default_storage_class`,
and QingStor takes a `*httpclient.Options` for `http_client_options`. Convert
values from configuration decoders to these types before passing them in.
An unknown map key returns a `services.PairUnsupportedError`. A type mismatch
matches `services.ErrRestrictionDissatisfied` via `errors.Is`. Validation errors
identify the key and omit the supplied value.

`Factory.FromMap` updates only the supplied fields. A nil or empty map leaves
the factory unchanged, as does any validation failure. Constructors validate
the entire map before applying explicit pairs in order. The last recognized
pair for each key wins. For compatibility, `WithPairs` ignores unrelated keys.
Provider-specific checks such as credential parsing run during initialization.

### 8.3 Connection String Format

```
<type>://[<name>][<work_dir>][?key=value&...]
```

Examples:
```
s3://my-bucket/data/2024?force_path_style=true&default_storage_class=STANDARD_IA
gcs://my-bucket/backups
fs:///tmp/storage
azblob://container/path?endpoint=https://account.blob.core.windows.net
```

The generator derives each factory's query schema from its options.
`services.ParseFactoryString` separates the path from the query and converts
values to the declared types. Explicit pairs take precedence. See the
[connection string guide](CONNECTION.md#names-paths-and-legacy-endpoints)
for the treatment of ambiguous names and legacy endpoints.

---

## 9. Code Generation Pipeline (`definitions/`)

This is the most distinctive aspect of go-storage's architecture. Almost all boilerplate is **generated from a single source of truth**.

### 9.1 Two-Level Generation

There are two distinct generation stages:

#### Stage 1 — Global generation (for `types/` and `pairs/`)

Triggered by `go generate` in `internal/cmd/definitions/`:

```go
// internal/cmd/definitions/main.go
func main() {
    def.GenerateIterator("../../../types/iterator.generated.go")
    def.GenerateInfo("../../../types/info.generated.go")
    def.GeneratePair("../../../pairs/generated.go")
    def.GenerateOperation("../../../types/operation.generated.go")
    def.GenerateObject("../../../types/object.generated.go")
    def.GenerateNamespace("../../../definitions/namespace.generated.go")
}
```

Input: hand-maintained spec files in `definitions/` (`operations.go`, `pairs.go`, `infos.go`).
Output: `types/*.generated.go`, `pairs/generated.go`.

#### Stage 2 — Per-service generation

Each service has its own mini-generator at `services/<name>/internal/cmd/`:

```go ignore
// services/s3/internal/cmd/main.go
func main() {
    def.GenerateService(Metadata, "generated.go")
}
```

Input: `meta.go` (hand-maintained) — declares the service's capabilities.
Output: `services/s3/generated.go`.

### 9.2 `meta.go` Structure

The heart of per-service generation. The developer declares exactly what the service supports. All 27 services in this repository use this V2 generator — there are no legacy `service.toml` files.

```go ignore
var Metadata = def.Metadata{
    Name: "s3",

    // Optional: extra package import paths needed by custom pair types.
    // Use when a pair's Type.Package refers to a package outside the
    // standard generator imports (context, io, net/http, strings, time,
    // errors, services, types).
    Imports: []string{
        "github.com/rgglez/go-storage/v5/pkg/httpclient",
    },

    Pairs: []def.Pair{ /* service-specific pairs */ },
    Infos: []def.Info{ /* system metadata fields */ },
    Factory: []def.Pair{ /* constructor pairs */ },

    // Service: must be set (even as def.Service{}) for storage-only services
    // to avoid a nil-interface panic in buildFeaturePairs().
    Service: def.Service{
        Features: types.ServiceFeatures{Create: true, Delete: true, Get: true, List: true},
        Create: []def.Pair{def.PairLocation},
        // ...
    },

    Storage: def.Storage{
        Features: types.StorageFeatures{
            VirtualDir: true, Read: true, Write: true, Delete: true,
            List: true, Stat: true, CreateMultipart: true,
            // ...
        },
        Read: []def.Pair{
            def.PairOffset, def.PairSize, def.PairIoCallback,
            pairServerSideEncryptionCustomerAlgorithm,
        },
        Write: []def.Pair{
            def.PairContentType, def.PairContentMD5, pairStorageClass,
            // ...
        },
        // one entry per declared feature
    },
}
```

### 9.3 What `GenerateService` produces

From `meta.go`, the generator outputs `generated.go` containing:

| Generated artifact | Description |
|---|---|
| `const Type` | Service type string (e.g., `"s3"`) |
| `ObjectSystemMetadata` | Typed struct for service-specific object metadata |
| `StorageSystemMetadata` | Typed struct for service-specific storage metadata |
| `pairStorage<Op>` structs | Parsed pair sets for each operation |
| `parse<Op>Pairs()` functions | Validates & extracts pairs for each operation |
| Public `Read(...)` wrappers | Validates features, calls private `read(...)` |
| `Factory` struct | Implements `services.Factory` interface |
| `init()` | Registers the factory in the global registry |

### 9.4 Manual vs. Generated Split

```
services/s3/
│
├── internal/cmd/meta.go      HAND-WRITTEN: what the service can do
│
├── generated.go              GENERATED: boilerplate (DO NOT EDIT)
│   ├─ Public method wrappers (Read, Write, Stat, ...)
│   ├─ Pair parsing structs
│   ├─ Feature validation
│   ├─ SystemMetadata types
│   └─ Factory + init()
│
├── storage.go                HAND-WRITTEN: real implementation
│   └─ Private methods: read(), write(), stat(), delete(), list(), ...
│
├── service.go                HAND-WRITTEN: real implementation
│   └─ Private methods: create(), delete(), get(), list()
│
├── utils.go                  HAND-WRITTEN: SDK helpers, formatters
├── iterator.go               HAND-WRITTEN: pagination state machines
└── errors.go                 HAND-WRITTEN: error mapping
```

The generated public wrapper calls the private method. If `meta.go` does not
declare the operation, the wrapper returns
`types.NewOperationNotImplementedError` instead. For example:

```go ignore
// generated.go  (DO NOT EDIT)
func (s *Storage) Read(path string, w io.Writer, pairs ...types.Pair) (n int64, err error) {
    ctx := context.Background()
    return s.ReadWithContext(ctx, path, w, pairs...)
}

func (s *Storage) ReadWithContext(ctx context.Context, path string, w io.Writer, pairs ...types.Pair) (n int64, err error) {
    defer func() {
        err = s.formatError("read", err, path)
    }()
    // Explicit pairs come first, followed by the operation defaults.
    pairs = append(pairs[:len(pairs):len(pairs)], s.defaultPairs.Read...)
    var opt pairStorageRead
    opt, err = s.parsePairStorageRead(pairs)
    if err != nil {
        return
    }
    return s.read(ctx, strings.ReplaceAll(path, "\\", "/"), w, opt)
}

// storage.go  (hand-written)
func (s *Storage) read(ctx context.Context, path string, w io.Writer, opt pairStorageRead) (n int64, err error) {
    // Actual AWS SDK call here
    input := &s3sdk.GetObjectInput{ Bucket: &s.name, Key: aws.String(rp) }
    if opt.HasOffset { input.Range = ... }
    // ...
}
```

---

## 10. Implementing a Service

To add a new backend, a developer follows these steps:

1. **Create the module**:
   ```
   services/mybackend/
   ├── go.mod
   ├── Makefile
   └── internal/cmd/
       ├── main.go    # calls def.GenerateService(Metadata, "generated.go")
       └── meta.go    # declares capabilities
   ```

2. **Write `meta.go`**: Declare features, pairs per operation, and any custom metadata fields.

3. **Run `go generate`**: This produces `generated.go`.

4. **Implement manual code**:
   - `service.go` — service-level operations (`create`, `delete`, `get`, `list`)
   - `storage.go` — object operations (`read`, `write`, `stat`, `delete`, `list`, ...)
   - `utils.go` — SDK helpers, credential/endpoint handling, request formatters
   - `iterator.go` — pagination state machine (`nextObjectPage`, `nextStoragePage`, etc.)
   - `errors.go` — map backend errors to `go-storage` error codes

5. **Write tests** in `services/mybackend/tests/`.

6. **Document the provider** in `docs/README/services/mybackend.md`. Copy the
   "Supported Interfaces" section of another page and update it with
   `go run ./internal/cmd/audit -docs`. Then regenerate the API matrix with
   `go run ./internal/cmd/audit > /tmp/matrix.csv` and copy the result to
   `docs/README/API-MATRIX.csv`.

7. **Set the status** by adding a row to [SERVICE-STATUS.md](SERVICE-STATUS.md).
   `TestServiceStatus` checks it against the tests of the module.

Only the private lowercase methods need to be written by hand. All public API surface, pair parsing, and feature gating is generated.

---

## 11. S3 Service — Worked Example

### Initialization flow

```
services.NewStoragerFromString("s3://bucket/data")
  │
  ├─ Parse connection string → type="s3", name="bucket", work_dir="/data"
  │
  ├─ Call factoryRegistry["s3"]() → new *s3.Factory
  │
  ├─ factory.FromString(conn)   → sets pairs
  ├─ factory.WithPairs(extra...) → merges pairs
  │
  └─ factory.NewStorager()
       ├─ Build aws.Config (credentials, region, endpoint options)
       ├─ Create s3.Client from SDK
       └─ Return &Storage{service: client, name: "bucket", workDir: "/data"}
```

### Read operation flow

```
store.Read("report.pdf", writer, pairs.WithOffset(1024))
  │
  ├─ generated.go: ReadWithContext()
  │    ├─ Check features.Read == true
  │    ├─ parseStorageReadPairs() → pairStorageRead{Offset: 1024, HasOffset: true}
  │    └─ call s.read(ctx, "report.pdf", writer, opt)
  │
  └─ storage.go: read()
       ├─ rp = s.getAbsPath("report.pdf")  → "/data/report.pdf"
       ├─ Build GetObjectInput{Bucket, Key, Range: "bytes=1024-"}
       ├─ s.service.GetObject(ctx, input)
       ├─ if opt.HasIoCallback: wrap reader with iowrap.CallbackReadCloser
       └─ io.Copy(writer, body)
```

### Iterator flow (object listing)

```
store.List("prefix/")
  │
  └─ generated.go → storage.go: list()
       ├─ Create objectPageStatus{} with prefix and delimiter
       └─ Return types.NewObjectIterator(ctx, s.nextObjectPageByPrefix, status)
            │
            iter.Next() calls:
            └─ storage.go: nextObjectPageByPrefix(ctx, page)
                 ├─ s.service.ListObjectsV2(ctx, input)
                 ├─ Append *types.Object for each result to page.Data
                 ├─ Save the S3 marker for use after the page is consumed
                 └─ Return IterateDone when IsTruncated == false
```

---

## 12. Utility Packages (`pkg/`)

| Package | Purpose |
|---------|---------|
| `pkg/iowrap` | Wraps `io.Reader`/`io.Writer` with progress callbacks, size limits, and transformation |
| `pkg/httpclient` | Shared HTTP client with timeout and retry configuration |
| `pkg/fswrap` | Wraps `os.File` and filesystem operations for the `fs` service |
| `pkg/headers` | Parse and build HTTP headers (Content-Type, Content-MD5, Range, etc.) |
| `pkg/randbytes` | Generate random byte slices for testing |

### `iowrap` in detail

A key utility used by almost every service:

```go
// Wrap a reader with a progress callback
r = iowrap.CallbackReadCloser(r, func(bs []byte) {
    atomic.AddInt64(&bytesRead, int64(len(bs)))
})

// Stop reading after maxBytes
r = iowrap.LimitReadCloser(r, maxBytes)
```

---

## 13. Module and Dependency Structure

### Core module (`go.mod`)

```
module github.com/rgglez/go-storage/v5

require:
  github.com/Xuanwo/gg             v0.3.0   // Code generation DSL
  github.com/Xuanwo/templateutils  v0.2.0   // Template parsing for gen_service.go
  github.com/golang/mock           v1.6.0   // Interface mock generation
  github.com/google/uuid           v1.6.0
  github.com/sirupsen/logrus       v1.9.3
  github.com/stretchr/testify      v1.9.0
```

### Service modules (e.g., `services/s3/go.mod`)

```
module github.com/rgglez/go-storage/services/s3/v3

require:
  github.com/rgglez/go-storage/v5  v5.x.x
  github.com/aws/aws-sdk-go-v2     v1.x.x
  // ...

replace:
  github.com/rgglez/go-storage/v5 => ../../
```

Each service module uses a `replace` directive in development so it builds against the local core library. The service module paths follow the pattern `github.com/rgglez/go-storage/services/<name>` (with a major version suffix when applicable, e.g. `/v3`, `/v4`).

This means: importing `go-storage/v5` in your project does **not** pull in any cloud SDK. You only pay the dependency cost for the services you actually use.

---

## 14. Design Principles

| Principle | How it's applied |
|-----------|-----------------|
| **Write once, run anywhere** | Single `Storager` interface works against all backends |
| **Zero-cost abstraction** | Unused backends add no transitive dependencies (separate go.mod per service) |
| **Explicit capability model** | `Features()` returns a struct; callers can branch on available operations |
| **Type-safe configuration** | Generated `WithXxx()` pair constructors, no `interface{}` in user code |
| **Minimal manual boilerplate** | Only business logic is hand-written; all API surface is generated |
| **Lazy metadata** | `Object` fields are fetched on-demand and cached atomically |
| **Uniform pagination** | All listing APIs return an `*ObjectIterator` with a consistent `Next()` pattern |
| **Context-first for I/O** | Every remote operation has a `WithContext` variant |
| **Error categorization** | Backends map native errors to standard codes; callers inspect with `errors.Is` |
| **Resumable iteration** | Supported object listings expose safe checkpoints through [`ContinuationToken()`](#72-continuable-interface) |

---

## 15. Full Architecture Diagram

```
┌─────────────────────────────────────────────────────────────────────┐
│                           User Application                          │
│                                                                     │
│  store, _ := services.NewStoragerFromString("s3://bucket/data")     │
│  store.Write("file.txt", reader, size)                              │
│  iter, _ := store.List("prefix/")                                   │
└───────────────────────────────┬─────────────────────────────────────┘
                                │
                    ┌───────────▼────────────┐
                    │   services/new.go      │
                    │  Connection string     │
                    │  parsing & dispatch    │
                    └───────────┬────────────┘
                                │  lookup by type
                    ┌───────────▼────────────┐
                    │  services/factory.go   │
                    │  Global Factory        │
                    │  Registry (map)        │
                    └───────────┬────────────┘
                                │  factory.NewStorager()
          ┌─────────────────────┼──────────────────────────┐
          │                     │                          │
┌─────────▼──────┐   ┌──────────▼────────┐    ┌───────────▼────────┐
│  services/s3   │   │  services/gcs     │    │  services/fs       │
│                │   │                   │    │                    │
│ generated.go   │   │  generated.go     │    │  generated.go      │
│ (DO NOT EDIT)  │   │  (DO NOT EDIT)    │    │  (DO NOT EDIT)     │
│  ┌──────────┐  │   │   ┌──────────┐   │    │   ┌──────────┐    │
│  │ Wrappers │  │   │   │ Wrappers │   │    │   │ Wrappers │    │
│  │ Pair     │  │   │   │ Pair     │   │    │   │ Pair     │    │
│  │ parsing  │  │   │   │ parsing  │   │    │   │ parsing  │    │
│  │ Feature  │  │   │   │ Feature  │   │    │   │ Feature  │    │
│  │ gating   │  │   │   │ gating   │   │    │   │ gating   │    │
│  └────┬─────┘  │   │   └────┬─────┘   │    │   └────┬─────┘    │
│       │ calls  │   │        │ calls   │    │        │ calls    │
│  ┌────▼─────┐  │   │   ┌────▼─────┐  │    │   ┌────▼─────┐   │
│  │storage.go│  │   │   │storage.go│  │    │   │storage.go│   │
│  │service.go│  │   │   │service.go│  │    │   │service.go│   │
│  │utils.go  │  │   │   │utils.go  │  │    │   │utils.go  │   │
│  │iter.go   │  │   │   │iter.go   │  │    │   │iter.go   │   │
│  └────┬─────┘  │   │   └────┬─────┘  │    │   └────┬─────┘   │
└───────┼────────┘   └────────┼─────── ┘    └────────┼─────────┘
        │                     │                       │
   AWS SDK v2            GCS SDK                  os package
        │
        ▼
   Amazon S3 API


┌─────────────────── Code Generation Pipeline ────────────────────────┐
│                                                                     │
│  definitions/           internal/cmd/definitions/    types/         │
│  ┌───────────────┐      ┌────────────────────┐      ┌───────────┐  │
│  │ operations.go │─────▶│                    │─────▶│operation  │  │
│  │ pairs.go      │      │  GenerateOperation │      │.generated │  │
│  │ infos.go      │─────▶│  GeneratePair      │─────▶│.go        │  │
│  │ features.go   │      │  GenerateIterator  │      │           │  │
│  └───────────────┘      │  GenerateInfo      │─────▶│iterator   │  │
│                         │  GenerateObject    │      │.generated │  │
│                         │  GenerateNamespace │      │.go etc.   │  │
│                         └────────────────────┘      └───────────┘  │
│                                                                     │
│  services/s3/internal/cmd/                                          │
│  ┌───────────────┐      ┌────────────────────┐                     │
│  │  meta.go      │─────▶│  GenerateService   │─────▶ generated.go  │
│  │  (manual)     │      │  (reads meta +     │      (per service)  │
│  └───────────────┘      │   existing .go)    │                     │
│                         └────────────────────┘                     │
└─────────────────────────────────────────────────────────────────────┘
```

---

*This document was generated from analysis of the source code at `github.com/rgglez/go-storage/v5`.*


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
