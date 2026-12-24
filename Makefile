GO ?= go
PYTHON ?= python3
BIN := $(CURDIR)/bin
GOLANGCI_LINT_VERSION := v2.16.0
QUALITY_CURRENT := $(CURDIR)/docs/quality/current
QUALITY_PREVIOUS_BASELINE ?=
# The accepted images hold for one toolchain, processor and concurrency. ARM and later amd64 levels may fuse
# multiply-add, which rounds some coordinates differently.
QUALITY_GO = GOARCH=amd64 GOAMD64=v1 GOTOOLCHAIN=go1.27.5 GOMAXPROCS=3 $(GO) -C docs/performance/reference
export GOBIN := $(BIN)

.PHONY: check fmt-check lint test quality-test quality-clean quality-capture quality-check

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

# Keep the visual regression gate separate from the ordinary development checks.
quality-test:
	$(PYTHON) -m unittest discover -s docs/quality -p 'test_*.py'
	$(QUALITY_GO) test -mod=readonly ./cmd/quality

quality-clean:
	@mkdir -p "$(QUALITY_CURRENT)"
	@rm -f "$(QUALITY_CURRENT)/captures.json" "$(QUALITY_CURRENT)/regression.json" "$(QUALITY_CURRENT)/summary.md" "$(QUALITY_CURRENT)/review.html"

quality-capture: quality-clean
	$(QUALITY_GO) run -mod=readonly ./cmd/quality \
		-engines lines -lines-revision "$$(git rev-parse --verify HEAD)" \
		-output "$(QUALITY_CURRENT)/captures.json" -artifacts "$(QUALITY_CURRENT)" -timeout 30s

quality-check: quality-clean
	$(MAKE) --no-print-directory quality-test
	@capture_status=0; \
	$(MAKE) --no-print-directory quality-capture || capture_status=$$?; \
	check_status=0; \
	$(PYTHON) docs/quality/regression.py check \
		--captures "$(QUALITY_CURRENT)/captures.json" \
		--artifacts "$(QUALITY_CURRENT)" \
		--baseline docs/quality/baseline.json \
		$(if $(QUALITY_PREVIOUS_BASELINE),--previous-baseline "$(QUALITY_PREVIOUS_BASELINE)") \
		--output "$(QUALITY_CURRENT)/regression.json" \
		--markdown "$(QUALITY_CURRENT)/summary.md" \
		--html "$(QUALITY_CURRENT)/review.html" || check_status=$$?; \
	if [ "$$capture_status" -ne 0 ]; then exit "$$capture_status"; fi; \
	exit "$$check_status"
