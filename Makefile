GO ?= go
PYTHON ?= python3
BIN := $(CURDIR)/bin
GOLANGCI_LINT_VERSION := v2.16.0
QUALITY_CURRENT := $(CURDIR)/docs/quality/current
QUALITY_PREVIOUS_BASELINE ?=
export GOBIN := $(BIN)

.PHONY: check fmt-check lint test quality-test quality-capture quality-check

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
# These settings must match the reviewed baseline and quality.yml.
quality-test:
	$(PYTHON) -m unittest discover -s docs/quality -p 'test_*.py'
	GOTOOLCHAIN=go1.27.5 GOMAXPROCS=3 $(GO) -C docs/performance/reference test -mod=readonly ./cmd/quality

quality-capture:
	@mkdir -p "$(QUALITY_CURRENT)"
	@rm -f "$(QUALITY_CURRENT)/captures.json" "$(QUALITY_CURRENT)/regression.json" "$(QUALITY_CURRENT)/summary.md" "$(QUALITY_CURRENT)/review.html"
	GOTOOLCHAIN=go1.27.5 GOMAXPROCS=3 $(GO) -C docs/performance/reference run -mod=readonly ./cmd/quality \
		-engines lines -lines-revision "$$(git rev-parse --verify HEAD)" \
		-output "$(QUALITY_CURRENT)/captures.json" -artifacts "$(QUALITY_CURRENT)" -timeout 30s

quality-check:
	@mkdir -p "$(QUALITY_CURRENT)"
	@rm -f "$(QUALITY_CURRENT)/captures.json" "$(QUALITY_CURRENT)/regression.json" "$(QUALITY_CURRENT)/summary.md" "$(QUALITY_CURRENT)/review.html"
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
