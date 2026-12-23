GO ?= go
BIN := $(CURDIR)/bin
GOLANGCI_LINT_VERSION := v2.16.0
export GOBIN := $(BIN)

.PHONY: check fmt-check lint test

check: fmt-check lint test

fmt-check:
	@files="$$(gofmt -l .)" || exit 1; test -z "$$files" || { echo "gofmt required:" >&2; echo "$$files" >&2; exit 1; }

lint: $(BIN)/golangci-lint
	$(BIN)/golangci-lint config verify
	$(BIN)/golangci-lint run

$(BIN)/golangci-lint: go.mod .golangci.yml Makefile
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

test:
	$(GO) test -race ./...
