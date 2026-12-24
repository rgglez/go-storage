# Connection Strings

go-storage supports initializing any storage backend from a single connection string, following a URL-like syntax. This is the recommended approach when the backend type and its parameters are determined at runtime (e.g., from a configuration file or environment variable).

## `NewStoragerFromString`

```go
func NewStoragerFromString(conn string, ps ...types.Pair) (types.Storager, error)
```

**Package**: `github.com/rgglez/go-storage/v5/services`

Creates a [`types.Storager`](../../types/) from a connection string. An optional list of [`types.Pair`](../../pairs/) values can be provided to override or supplement parameters encoded in the string.

**How it works**:

1. Parses the scheme (e.g., `s3`, `fs`, `oss`) and the rest of the connection string.
2. Looks up the registered `Factory` for that scheme in the service registry.
3. Calls `Factory.FromString()` with the remaining connection string, then `Factory.WithPairs()` with any extra pairs.
4. Calls `Factory.NewStorager()` to instantiate the backend.
5. If no factory is registered for the scheme, falls back to the legacy pair-based initializer.

The service package must be imported (even if unused) so its `init()` function runs and registers the factory:

```go
import _ "github.com/rgglez/go-storage/services/s3/v3"
```

### Companion functions

| Function | Description |
|----------|-------------|
| `NewStoragerFromString(conn, ps...)` | Create a `Storager` from a connection string |
| `NewServicerFromString(conn, ps...)` | Create a `Servicer` from a connection string (bucket/container management) |
| `NewStorager(ty, ps...)` | Create a `Storager` by service type name and pairs |
| `NewServicer(ty, ps...)` | Create a `Servicer` by service type name and pairs |
| `NewFactoryFromString(conn, ps...)` | Low-level: parse a connection string and return the populated `Factory` |

---

## Connection string format

```
<type>://[<name>][<work_dir>][?key=value&...]
```

| Component | Required | Description |
|-----------|----------|-------------|
| `type` | Yes | Service identifier: `s3`, `fs`, `oss`, `gcs`, `cos`, … |
| `name` | Depends | Storage container (bucket name, etc.). Must **not** contain `/`. |
| `work_dir` | No | Path prefix inside the container. Must start with `/`. |
| `?key=value` | No | Additional pairs encoded as URL query parameters. |

Pass the whole string to the functions in `services`. When calling
`Factory.FromString` directly, pass only the part after `://`. The service
type starts with an ASCII letter. Subsequent characters can also include
digits and `+`, `.`, `-` or `_`. An empty body such as `memory://` is valid.
The provider checks required settings when it opens the service or storage.

### Names, paths and legacy endpoints

For a factory with a container name, the first component identifies that
container. Dots in a name have no special meaning. A leading slash starts a
path with no container. The parser preserves the slashes in the path and
splits off the query before looking for path separators. [TAR](services/tar.md#connection-string) and
[ZIP](services/zip.md#connection-string) split the archive path from the
optional prefix at the first `.tar/` or `.zip/`, respectively.

| Connection | Name | Work directory | Endpoint |
|---|---|---|---|
| `s3://my-bucket/data/` | `my-bucket` | `/data/` | unset |
| `s3://archive.example.com/bucket/` | `archive.example.com` | `/bucket/` | unset |
| `s3://bucket/?endpoint=https://archive.example.com` | `bucket` | `/` | `https://archive.example.com` |
| `s3://http:localhost:9000/bucket/data/` | `bucket` | `/data/` | `http:localhost:9000` |
| `s3://hmac:AK:SK@https://host/bucket/data/` | `bucket` | `/data/` | `https://host` |
| `fs:///tmp/myapp` | unset | `/tmp/myapp` | unset |

A bare host is ambiguous. To migrate an old connection such as
`s3://archive.example.com/bucket/`, move the host to the `endpoint` query
option as shown above. For factories with a name, `:` or `@` in the first
component selects the legacy syntax. An endpoint-capable provider accepts
`[credential@]endpoint/name/path`, including `host:port` and protocol-prefixed
endpoints. Providers without an endpoint can use a credential prefix if
they support credentials. Use `?name=...` for a literal name containing a
reserved marker. Endpoint protocols and credentials must be supported by
the provider.

Providers without a name use the entire absolute path as the work directory.
If they support an endpoint or credential, a nonempty first component
retains its legacy service meaning. For local files use `fs:///tmp/myapp`.

### Query options and precedence

Generated factories apply path settings first, then query options from left
to right, followed by explicit pairs in call order. The last assignment wins.
A bare boolean flag means `true`. Use `flag=false` to disable it. Other
options require `=`. An empty string can be supplied as `key=`.

Query values can include `/`, `?`, `=` and literal `+`. Use `%26` for an
ampersand, `%25` for a percent sign and `%20` for a space. Only query values
are percent-decoded. Invalid escapes, unknown options and invalid values
return an error before any changes are applied to the factory. Each factory
accepts only its declared options. Pass complex values such as client
configuration pointers via pairs or a [map](ARCHITECTURE.md#map-options-and-precedence).

### Supported parameter types in query strings

These examples illustrate the supported conversions across schemas. Availability depends on the provider.

| Go type | Example |
|---------|---------|
| `string` | `location=us-east-1` |
| `bool` | `force_path_style=true` |
| `int` | `multipart_threshold=10` |
| `int64` | `offset=1048576` |
| `uint64` | `size=2097152` |
| `[]byte` | base64-encoded value |
| `time.Duration` | `timeout=30s` |

### Special query parameter prefixes

| Prefix | Meaning | Example |
|--------|---------|---------|
| `enable_` | Activate a feature flag | `enable_virtual_dir` |
| `default_` | Set a default for operations that declare the option | `default_storage_class=STANDARD_IA` |

For example, `s3://bucket/?default_storage_class=STANDARD_IA&default_server_side_encryption=AES256`
sets defaults for the S3 operations that accept each parameter. An explicit
operation pair takes precedence. To set different values for individual
operations, supply [operation defaults](ARCHITECTURE.md#44-default-pairs)
as extra pairs or via a map.

---

## Examples

### Amazon S3

```go
package main

import (
    "fmt"
    "log"

    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/s3/v3" // register s3 factory
)

func main() {
    // Minimal — credentials and region embedded in the connection string.
    store, err := services.NewStoragerFromString(
        "s3://my-bucket/data/?credential=hmac:ACCESS:SECRET&location=us-east-1",
    )
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(store.Metadata().GetName())
}
```

```go
// S3-compatible endpoint (e.g. MinIO, DigitalOcean Spaces).
store, err := services.NewStoragerFromString(
    "s3://my-bucket/uploads/?credential=hmac:ACCESS:SECRET&endpoint=https://nyc3.digitaloceanspaces.com&location=nyc3&force_path_style=true",
)
```

```go
// With extra pairs supplied at call time (pairs override connection string values).
import (
    ps "github.com/rgglez/go-storage/v5/pairs"
)

store, err := services.NewStoragerFromString(
    "s3://my-bucket/",
    ps.WithCredential("hmac:ACCESS:SECRET"),
    ps.WithLocation("eu-west-1"),
)
```

**Required parameters for S3**

| Parameter | Connection string key | Description |
|-----------|-----------------------|-------------|
| Credential | `credential` | `hmac:<access_key>:<secret_key>` |
| Bucket | `name` (path component) | Bucket name — place it immediately after `://` |
| Region | `location` | AWS region, e.g. `us-east-1` |

**Optional parameters for S3**

| Parameter | Connection string key | Description |
|-----------|-----------------------|-------------|
| Endpoint | `endpoint` | Custom S3-compatible endpoint URL |
| Work dir | `work_dir` (path component) | Key prefix within the bucket |
| Path style | `force_path_style` | `true` for MinIO / localhost deployments |
| Acceleration | `use_accelerate` | `true` to enable S3 Transfer Acceleration |

---

### Local file system (`fs`)

The `fs` backend needs no credentials or endpoint — only an optional `work_dir`.

```go
package main

import (
    "log"

    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/fs/v4" // register fs factory
)

func main() {
    // Root of the filesystem.
    store, err := services.NewStoragerFromString("fs:///")
    if err != nil {
        log.Fatal(err)
    }
    _ = store

    // Specific working directory.
    store, err = services.NewStoragerFromString("fs:///tmp/myapp")
    if err != nil {
        log.Fatal(err)
    }
    _ = store
}
```

```go
// Read a file via the storager.
n, err := store.Read("report.pdf", w)
```

**Parameters for `fs`**

| Parameter | Connection string key | Description |
|-----------|-----------------------|-------------|
| Work dir | path component after `fs://` | Absolute path used as the root for all operations. Defaults to `/`. |

> The `fs` scheme has no `name` component — use the path directly: `fs:///path/to/dir`.

---

### Alibaba Cloud OSS (`oss`)

```go
package main

import (
    "log"

    "github.com/rgglez/go-storage/v5/services"
    _ "github.com/rgglez/go-storage/services/oss/v3" // register oss factory
)

func main() {
    // Static credentials.
    store, err := services.NewStoragerFromString(
        "oss://my-bucket/data/?credential=hmac:ACCESS_KEY_ID:ACCESS_KEY_SECRET&endpoint=https://oss-cn-hangzhou.aliyuncs.com",
    )
    if err != nil {
        log.Fatal(err)
    }
    _ = store
}
```

```go
// STS temporary credentials: pass "env" as credential value.
// Set ALIBABA_CLOUD_ACCESS_KEY_ID, ALIBABA_CLOUD_ACCESS_KEY_SECRET,
// and ALIBABA_CLOUD_SECURITY_TOKEN in your environment before running.
store, err := services.NewStoragerFromString(
    "oss://my-bucket/?credential=env&endpoint=https://oss-cn-shanghai.aliyuncs.com",
)
```

```go
// With extra pairs supplied at call time.
import (
    ps "github.com/rgglez/go-storage/v5/pairs"
)

store, err := services.NewStoragerFromString(
    "oss://my-bucket/backups/",
    ps.WithCredential("hmac:ACCESS_KEY_ID:ACCESS_KEY_SECRET"),
    ps.WithEndpoint("https://oss-cn-beijing.aliyuncs.com"),
)
```

**Required parameters for OSS**

| Parameter | Connection string key | Description |
|-----------|-----------------------|-------------|
| Credential | `credential` | `hmac:<access_key_id>:<access_key_secret>` or `env` |
| Bucket | `name` (path component) | Bucket name — place it immediately after `://` |
| Endpoint | `endpoint` | OSS regional endpoint URL |
| Region | `location` | Only for endpoints that do not name the region, such as custom domains. See [Signature version](services/oss.md#signature-version) |

**Optional parameters for OSS**

| Parameter | Connection string key | Description |
|-----------|-----------------------|-------------|
| Work dir | `work_dir` (path component) | Key prefix within the bucket |

---

## Error handling

```go
import (
    "errors"

    "github.com/rgglez/go-storage/v5/services"
)

store, err := services.NewStoragerFromString("s3://my-bucket/?force_path_style=invalid")
if err != nil {
    var initErr services.InitError
    if errors.As(err, &initErr) {
        // initErr.Type  — service type (e.g. "s3")
        // initErr.Op    — failed operation (e.g. "new_factory", "parse_conn")
        // initErr.Err   — underlying error
    }
    if errors.Is(err, services.ErrServiceNotRegistered) {
        // The blank-import for the service package is missing.
    }
    log.Fatal(err)
}
```

Common errors:

| Error | Cause |
|-------|-------|
| `ErrServiceNotRegistered` | The service package was not imported (missing blank import). |
| `ErrConnectionStringInvalid` | The scheme, legacy prefix or a query option is invalid. Check with `errors.Is`. |
| Service-specific init error | A required pair (`credential`, `location`, `endpoint`, …) is missing. |

---

## Learn more

The specific instructions for each service is provided in the respective service's documentation.

---

## References

- [`services/factory.go`](../../services/factory.go) — `NewStoragerFromString` implementation
- [RFC-90](../rfcs/90-re-support-initialization-via-connection-string.md) — Connection string design
- [RFC-700](../rfcs/700-config-features-and-defaultpairs-via-connection-string.md) — Feature flags and default pairs via connection string
- [RFC-970](../rfcs/970-service-factory.md) — Service factory design
- [S3 backend docs](services/s3.md)
- [fs backend docs](services/fs.md)
- [OSS backend docs](services/oss.md)
