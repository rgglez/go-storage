[![Services Test Storj](https://github.com/rgglez/go-storage/actions/workflows/services-test-storj.yml/badge.svg)](https://github.com/rgglez/go-storage/actions/workflows/services-test-storj.yml)

# storj

[Storj DCS] (Decentralized Cloud Storage) support for [go-storage].

[Storj DCS]: https://www.storj.io
[go-storage]: https://github.com/rgglez/go-storage

## Install

```bash
go get github.com/rgglez/go-storage/services/storj
```

## Usage

Use a serialized Storj access grant with the `apikey:` prefix. See the
[configuration and bucket operations](../../docs/README/services/storj.md)
and the [standalone storage example](examples/basic/main.go).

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
