# Dropbox integration tests

Use a dedicated [Dropbox app folder and access token](../../../docs/README/services/dropbox.md#getting-a-dropbox-access-token).
Each suite creates, overwrites and deletes synthetic data under a different UUID.
Cleanup checks that the directory is gone. If the process is interrupted, check
the test directory printed by `-v` before removing any leftover files.

From `services/dropbox`, run the following in Bash. Paste only the token when
prompted. The subshell keeps the credential out of the command history and
discards the environment variables on exit.

```bash
(
  set +x
  read -rsp "Dropbox access token: " token || exit 1
  echo
  test -n "$token" || exit 1
  export STORAGE_DROPBOX_CREDENTIAL="apikey:$token"
  unset token
  export STORAGE_DROPBOX_INTEGRATION_TEST=on
  go test -mod=readonly -race -count=1 -p 1 -timeout=12m -v . ./tests
)
```

Run the packages sequentially to avoid concurrent writes to the same account.
The [storage suites](storage_test.go) cover storage, directories, append, copy
and move. [TestResumeListing](../continuation_test.go) requests two entries per
page and compares paths and file IDs against an uninterrupted listing in both
directory and recursive modes. The test uses five small files.

In CI, supply `STORAGE_DROPBOX_CREDENTIAL` in the form `apikey:<access_token>`
through the runner's secret store and set `STORAGE_DROPBOX_INTEGRATION_TEST=on`.
The existing `make integration_test` target runs only `./tests`. To include
the cursor test, use the Go command above.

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
