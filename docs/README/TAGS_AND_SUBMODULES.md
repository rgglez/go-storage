# 🏷️ How to generate the packages for the sub-modules

```go-storage``` includes Go sub-modules within subdirectories of the project. The original author chose this organization because there were too many sub-modules and creating a separated Git project for each one was more difficult to maintain.

The Go toolchain resolves a sub-module tag by its path prefix (e.g. `services/fs/`) directly against any commit — no special branch or file isolation is needed.

## 📐 Rules

- **Tag prefix = directory.** A module in `services/fs` is tagged `services/fs/vX.Y.Z`. Its module path must be `github.com/rgglez/go-storage/services/fs`, plus `/vN` when the major version is 2 or higher.
- **Tag major = module path major.** Go rejects `services/azblob/v0.0.1` for the module `.../services/azblob/v3`. Its first valid tag is `services/azblob/v3.0.0`.
- **Dependencies first.** The `replace` directives only work inside this repository. Consumers get the versions in the `require` lines, so those versions must already be published and contain every symbol the service uses.
- **Never move a pushed tag.** The Go module proxy and checksum database keep the first content they see. Publish a new version instead.

`TestReleaseModules` checks the module paths and that all modules require the same version of the core, `credential` and `endpoint`:

```bash
go test -run TestReleaseModules ./internal/cmd/audit
```

It does not check that the required versions contain the API that the services use. Raise the `require` lines whenever a service starts using a new symbol of another module.

## 🔢 Choosing the version

| Change | Version |
|--------|---------|
| Fixes only | PATCH (default) |
| New exported API or newly enabled operations | MINOR (`BUMP=minor`) |
| Removed or changed exported API | MAJOR: change the module path and all imports first. The Makefile does not automate this |

## 🚢 Publishing the core and the services

Work on an up-to-date `master` with a clean tree and passing tests. Replace `v5.1.0` with your version.

1. If `credential` or `endpoint` changed, choose their versions too.
1. Set those versions and the new core version in the `require` lines of every service and of `examples`, then commit. The `replace` directives let the repository build before the tags exist.
1. Move the "Unreleased" section of the [change log](CHANGELOG.md) under the release date.
1. Create the tags on that commit. The core goes first: `next-tag-service` stops if a required version has no tag.

   ```bash
   make next-tag-credential   # only if it changed
   make next-tag-endpoint     # only if it changed
   make next-tag BUMP=minor
   for d in services/*/; do
     s=$(basename "$d")
     [ "$s" = example ] || make next-tag-service SERVICE="$s" BUMP=minor || break
   done
   ```

1. Review them with `git tag --points-at HEAD`. A local tag can still be deleted with `git tag -d <tag>`.
1. Push `master`, then the dependencies, then the services.

   ```bash
   git push origin master
   make push-next-tag         # and push-tag-credential / push-tag-endpoint if tagged
   for d in services/*/; do
     s=$(basename "$d")
     [ "$s" = example ] || make push-tag-service SERVICE="$s" || break
   done
   ```

1. From an empty directory outside the repository, check that each module can be installed and compiled.

   ```bash
   go mod init check
   go get github.com/rgglez/go-storage/services/fs/v4@v4.1.0
   go build github.com/rgglez/go-storage/services/fs/v4
   ```

1. Record the published versions in the change log.

## 🧰 Makefile targets

The `next-tag*` targets create a local tag. They take the major version from `go.mod` and ignore older tags with a different one. The `push-*` targets push the highest valid tag of the module.

| Module | Create | Push |
|--------|--------|------|
| `services/<name>` | `make next-tag-service SERVICE=<name>` | `make push-tag-service SERVICE=<name>` |
| `credential` | `make next-tag-credential` | `make push-tag-credential` |
| `endpoint` | `make next-tag-endpoint` | `make push-tag-endpoint` |
| Root | `make next-tag` | `make push-next-tag` |

`make latest-tags` lists the highest tag of each module.

To tag by hand:

```bash
git tag services/fs/v4.1.0
git push origin services/fs/v4.1.0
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
