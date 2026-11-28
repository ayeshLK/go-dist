SHELL := bash

GO ?= go
BIN := bin
VERSION ?= 0.0.0-dev
OUTPUT_DIR ?= dist

.PHONY: check build release
check:
	@set -eu -o pipefail; \
	unformatted="$$(git ls-files -z '*.go' | xargs -0 gofmt -l)"; \
	if [ -n "$$unformatted" ]; then \
		echo "These files need gofmt:"; echo "$$unformatted"; exit 1; \
	fi
	$(GO) mod verify
	$(GO) vet -mod=readonly ./...
	$(GO) test -mod=readonly ./...
	$(MAKE) build

build:
	@mkdir -p $(BIN)
	$(GO) build -mod=readonly -o $(BIN)/go-dist .

release:
	bash scripts/build-release.sh $(VERSION) $(OUTPUT_DIR)
