# webdav

The WebDAV module supports file operations and directory listings with HTTP
Basic authentication. See the [configuration and usage guide](../../docs/README/services/webdav.md)
for supported methods, limitations and integration tests.

With `STORAGE_WEBDAV_ENDPOINT` and `STORAGE_WEBDAV_CREDENTIAL` configured,
run the example from this directory to list files or read one to standard output.

```bash
go run ./examples/basic
go run ./examples/basic hello.txt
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
