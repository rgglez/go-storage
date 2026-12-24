# ZIP archive storage

The `github.com/rgglez/go-storage/services/zip` module provides read-only access to
local ZIP archives. See the [configuration and usage guide](../../docs/README/services/zip.md)
for connection strings, prefix listings, byte ranges and resource cleanup.

```bash
go test -race ./...
go run ./examples/basic /path/to/archive.zip
go run ./examples/basic /path/to/archive.zip docs/hello.txt
```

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
