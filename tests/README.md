# Storage Integration Test

This package contains shared integration suites for storage adapters. Run them
against a disposable working directory. The suites create and delete objects.

- [TestBlocker](blocker.go) stages named blocks, replaces one, checks the
  listing and publishes a different order. It requires `CreateBlock`,
  `WriteBlock`, `ListBlock` and `CombineBlock`.
- [TestPager](pager.go) takes the provider's page size in bytes. It checks
  out-of-order updates, overwrites, sparse reads and an unaligned read range.
  It requires `CreatePage` with `pairs.WithSize` and `WritePage`.

Both suites use `types.Storager` directly. See the [Azure Blob integration
tests](../services/azblob/tests/transfer_test.go) for an example.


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
