APP_NAME ?= hecate
APP_HASH ?= $(shell git rev-parse HEAD 2>/dev/null || echo none)
GOARCH   ?= $(shell go env GOARCH)

# The build's version, <package.json version>-<kind>[.<build>]: CI passes VERSION_SUFFIX
# (RELEASE, PRE-RELEASE.<n>, SNAPSHOT.<n>); a local build is a SNAPSHOT. APP_NAME also
# sets the configuration's environment prefix (hecate => HECATE_*).
PKG_VERSION    := $(shell sed -n 's/^ *"version": *"\([^"]*\)".*/\1/p' package.json)
VERSION_SUFFIX ?= SNAPSHOT
VERSION        := $(PKG_VERSION)-$(VERSION_SUFFIX)
LDFLAGS        := -s -w -X main.AppName=$(APP_NAME) -X main.AppVersion=$(VERSION) -X main.AppHash=$(APP_HASH)

# Tools CI installs at these versions; the targets that use them refuse any other.
GOLANGCI_LINT_VERSION := 2.14.0
TRIVY_VERSION         := 0.76.2
BUF_VERSION           := 1.50.0

# $(call require,<tool>,<version>,<command printing its version>)
require = @out="$$($(3) 2>&1)"; echo "$$out" | grep -Eq '(^|[^0-9.])$(subst .,\.,$(2))([^0-9.]|$$)' || \
	{ echo "$(1) $(2) is required; found: $$(echo "$$out" | head -1)"; exit 1; }

.PHONY: build build-linux sbom lint test cover proto

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(APP_NAME) ./cmd

build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=$(GOARCH) go build -trimpath -ldflags "$(LDFLAGS)" -o bin/linux_$(GOARCH)/$(APP_NAME) ./cmd

# The bill of materials of the Linux binary, as CycloneDX JSON: the Go modules compiled
# into it, read from the build information Go embeds (kept by -s -w).
sbom: build-linux
	$(call require,trivy,$(TRIVY_VERSION),trivy --version)
	@mkdir -p sbom
	trivy rootfs --quiet --format cyclonedx --output sbom/$(APP_NAME)-$(VERSION).cdx.json bin/linux_$(GOARCH)/$(APP_NAME)
	@echo "sbom/$(APP_NAME)-$(VERSION).cdx.json"

lint:
	$(call require,golangci-lint,$(GOLANGCI_LINT_VERSION),golangci-lint version)
	golangci-lint run ./...

# Lints the plugin contracts (buf.yaml), then generates their gRPC code (buf.gen.yaml).
proto:
	go run github.com/bufbuild/buf/cmd/buf@v$(BUF_VERSION) lint
	go run github.com/bufbuild/buf/cmd/buf@v$(BUF_VERSION) generate

test:
	go test -race ./...

# The mocks (mock_based_*.go) are test code: they are left out of the coverage total.
cover:
	go test -race -coverprofile=coverage.out ./...
	@grep -v '/mock_based_' coverage.out > coverage.tmp && mv coverage.tmp coverage.out
	go tool cover -func=coverage.out | tail -1

# make -s print-<VARIABLE> prints a variable, so CI reads tool versions from here.
print-%:
	@echo '$($*)'
