# Oracle Cloud Infrastructure Object Storage

The `ocios` adapter supports buckets, object operations and multipart uploads
in commercial OCI regions. It is in beta. See the [configuration and integration
guide](../../docs/README/services/ocios.md) and the [read-only example](examples/basic/main.go).

Run `go test -race ./...` for the local HTTPS simulation. Hosted tests require
explicit opt-in and disposable resources.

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
