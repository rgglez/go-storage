SHELL := /bin/bash

SERVICE ?=
BUMP ?= patch

.PHONY: all check format vet build test generate tidy integration_test build-all test-all tidy-all test-report latest-tags \
	next-tag-service push-tag-service next-tag-credential push-tag-credential \
	next-tag-endpoint push-tag-endpoint next-tag push-next-tag

help:
	@echo "Please use \`make <target>\` where <target> is one of"
	@echo "  check               to do static check"
	@echo "  build               to create bin directory and build"
	@echo "  generate            to generate code"
	@echo "  test                to run test"
	@echo "  build-all           to build all packages"
	@echo "  test-report         to test every module and summarize the results"
	@echo "  latest-tags         to show the highest git tag for each Go module"
	@echo "  next-tag-service    create next tag for services/SERVICE (e.g. make next-tag-service SERVICE=oss BUMP=minor)"
	@echo "  push-tag-service    push latest services/SERVICE tag to origin"
	@echo "  next-tag-credential create next tag for credential"
	@echo "  push-tag-credential push latest credential tag to origin"
	@echo "  next-tag-endpoint   create next tag for endpoint"
	@echo "  push-tag-endpoint   push latest endpoint tag to origin"
	@echo "  next-tag            create next tag for root module"
	@echo "  push-next-tag       push latest root tag to origin"

check: vet

format:
	gofmt -w -l .

vet:
	go vet ./...

generate:
	go generate ./...
	gofmt -w -l .

build: tidy generate format check
	go build ./...

build-all:
	@status=0; for f in $$(find . -name go.mod); do  \
		d=$$(dirname $$f);                \
		if [ -f "$$d/Makefile" ]; then    \
			$(MAKE) -C $$d build || status=1;         \
		else                               \
			echo "skip $$d (no Makefile)"; \
		fi;                                \
	done; exit $$status

test:
	go test -race -coverprofile=coverage.txt -covermode=atomic -v ./...
	go tool cover -html="coverage.txt" -o "coverage.html"

test-all:
	@status=0; for f in $$(find . -name go.mod); do  \
		d=$$(dirname $$f);                \
		if [ -f "$$d/Makefile" ]; then    \
			$(MAKE) -C $$d test || status=1;          \
		else                               \
			echo "skip $$d (no Makefile)"; \
		fi;                                \
	done; exit $$status

# Builds and tests every module and lists the failures, the skipped tests and the
# operations that ran. MODULES limits the run, e.g. MODULES=services/fs.
test-report:
	@go run ./internal/cmd/testreport $(MODULES)

tidy:
	go mod tidy
	go mod verify

tidy-all:
	@status=0; for f in $$(find . -name go.mod); do \
		(cd $$(dirname $$f) && go mod tidy && go mod verify) || status=1; \
	done; exit $$status

latest-tags:
	@for f in $$(find . -name go.mod | sort); do                              \
		d=$$(dirname $$f);                                                    \
		if [ "$$d" = "." ]; then                                              \
			rel=".";                                                          \
			pattern='^v[0-9]+\.[0-9]+\.[0-9]+$$';                            \
		else                                                                   \
			rel=$${d#./};                                                     \
			pattern="^$${rel}/v[0-9]+\.[0-9]+\.[0-9]+$$";                    \
		fi;                                                                    \
		latest=$$(git tag | grep -E "$$pattern" | sort -V | tail -1);        \
		if [ -n "$$latest" ]; then                                            \
			printf "%-45s %s\n" "$$rel" "$$latest";                          \
		else                                                                   \
			printf "%-45s %s\n" "$$rel" "(no tags)";                         \
		fi;                                                                    \
	done

# The major version comes from go.mod, because Go rejects a tag whose major differs
# from the module path. $(1) is the module directory and $(2) the tag prefix.
define tag_vars
[ -f "$(1)/go.mod" ] || { echo "$(1) is not a module"; exit 1; }; \
	major=$$(sed -nE 's,^module .*/v([0-9]+)$$,\1,p' "$(1)/go.mod"); \
	latest=$$(git tag | grep -E "^$(2)v$${major:-[01]}\.[0-9]+\.[0-9]+$$" | sort -V | tail -1)
endef

# Refuses to tag a module before the go-storage versions that it requires.
define next_tag
	@$(call tag_vars,$(1),$(2)); \
	for dep in $$(sed -nE '/=>/d; s,.*github.com/rgglez/go-storage/(credential|endpoint|v5) (v[0-9.]+).*,\1/\2,p' "$(1)/go.mod"); do \
		dep=$${dep#v5/}; \
		git rev-parse -q --verify "refs/tags/$$dep" >/dev/null || { echo "$(1) requires $$dep, which has no tag yet"; exit 1; }; \
	done; \
	if [ -z "$$latest" ]; then \
		new=$${major:+$$major.0.0}; new=$${new:-0.1.0}; \
	else \
		IFS=. read -r x y z <<< "$${latest#$(2)v}"; \
		case "$(BUMP)" in \
			patch) new="$$x.$$y.$$((z + 1))";; \
			minor) new="$$x.$$((y + 1)).0";; \
			*) echo "BUMP must be patch or minor"; exit 1;; \
		esac; \
	fi; \
	echo "Creating tag: $(2)v$$new"; \
	git tag "$(2)v$$new"
endef

define push_tag
	@$(call tag_vars,$(1),$(2)); \
	if [ -z "$$latest" ]; then echo "No valid tags found for $(1)"; exit 1; fi; \
	echo "Pushing tag: $$latest"; \
	git push origin "$$latest"
endef

next-tag-service:
	@if [ -z "$(SERVICE)" ]; then echo "Usage: make next-tag-service SERVICE=<name> [BUMP=minor]"; exit 1; fi
	$(call next_tag,services/$(SERVICE),services/$(SERVICE)/)

push-tag-service:
	@if [ -z "$(SERVICE)" ]; then echo "Usage: make push-tag-service SERVICE=<name>"; exit 1; fi
	$(call push_tag,services/$(SERVICE),services/$(SERVICE)/)

next-tag-credential:
	$(call next_tag,credential,credential/)

push-tag-credential:
	$(call push_tag,credential,credential/)

next-tag-endpoint:
	$(call next_tag,endpoint,endpoint/)

push-tag-endpoint:
	$(call push_tag,endpoint,endpoint/)

next-tag:
	$(call next_tag,.,)

push-next-tag:
	$(call push_tag,.,)

clean:
	find . -type f -name 'generated.go' -delete
