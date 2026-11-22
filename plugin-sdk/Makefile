# Tools CI installs at these versions; the targets that use them refuse any other.
GOLANGCI_LINT_VERSION := 2.14.0
BUF_VERSION           := 1.50.0

# $(call require,<tool>,<version>,<command printing its version>)
require = @out="$$($(3) 2>&1)"; echo "$$out" | grep -Eq '(^|[^0-9.])$(subst .,\.,$(2))([^0-9.]|$$)' || \
	{ echo "$(1) $(2) is required; found: $$(echo "$$out" | head -1)"; exit 1; }

.PHONY: lint test cover proto

lint:
	$(call require,golangci-lint,$(GOLANGCI_LINT_VERSION),golangci-lint version)
	golangci-lint run ./...

# Lints the plugin contracts (buf.yaml), then generates their gRPC code (buf.gen.yaml).
proto:
	go run github.com/bufbuild/buf/cmd/buf@v$(BUF_VERSION) lint
	go run github.com/bufbuild/buf/cmd/buf@v$(BUF_VERSION) generate

test:
	go test -race ./...

# The mocks (mock packages) are test code: they are left out of the coverage total.
cover:
	go test -race -coverprofile=coverage.out ./...
	@grep -v '/mock/' coverage.out > coverage.tmp && mv coverage.tmp coverage.out
	go tool cover -func=coverage.out | tail -1

# make -s print-<VARIABLE> prints a variable, so CI reads tool versions from here.
print-%:
	@echo '$($*)'
