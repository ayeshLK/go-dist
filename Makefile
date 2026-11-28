SHELL := bash
.SHELLFLAGS := -eu -o pipefail -c

GO ?= go
BIN := bin

.PHONY: check build
check:
	@unformatted="$$(git ls-files -z '*.go' | xargs -0 gofmt -l)"; \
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
