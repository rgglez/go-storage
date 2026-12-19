## How run integration tests

### Run tests locally

Copy example files and update corresponding values.

```shell
cp Makefile.env.exmaple Makefile.env
```

Run tests

```shell
make integration_test
```

### Run against a local emulator

Follow [the local setup](../../../ENTORNO-PRUEBAS.md#63-fake-gcs-server-para-google-cloud-storage) to create the test bucket. For fake-gcs-server 1.52.3, set `-backend memory` to preserve directory markers and `-public-host 127.0.0.1:4443` for downloads.

```shell
(
  unset STORAGE_GCS_CREDENTIAL GOOGLE_APPLICATION_CREDENTIALS STORAGE_USE_GRPC
  export STORAGE_EMULATOR_HOST=http://127.0.0.1:4443
  export STORAGE_GCS_NAME=gostorage-test STORAGE_GCS_PROJECT_ID=gostorage-lab
  STORAGE_GCS_INTEGRATION_TEST=on go test -race -count=1 .
)
```

Only loopback addresses are accepted in emulator mode. Unset `STORAGE_EMULATOR_HOST` before using a real account.

### Run tests in CI

Set following environment variables:

```shell
export STORAGE_GCS_INTEGRATION_TEST=on
export STORAGE_GCS_CREDENTIAL=base64:base64-content
export STORAGE_GCS_NAME=bucketname
export STORAGE_GCS_PROJECT_ID=project-id
```

Run tests

```shell
make integration_test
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
