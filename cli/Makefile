APP_NAME ?= sauron
APP_HASH ?= $(shell git rev-parse HEAD 2>/dev/null || echo none)
GOOS     ?= $(shell go env GOOS)
GOARCH   ?= $(shell go env GOARCH)

# The build's version, <package.json version>-<kind>[.<build>]: CI passes VERSION_SUFFIX
# (RELEASE, PRE-RELEASE.<n>, SNAPSHOT.<n>); a local build is a SNAPSHOT. APP_NAME also
# sets the configuration's environment prefix (sauron => SAURON_*).
PKG_VERSION    := $(shell sed -n 's/^ *"version": *"\([^"]*\)".*/\1/p' package.json)
VERSION_SUFFIX ?= SNAPSHOT
VERSION        := $(PKG_VERSION)-$(VERSION_SUFFIX)
LDFLAGS        := -s -w -X main.AppName=$(APP_NAME) -X main.AppVersion=$(VERSION) -X main.AppHash=$(APP_HASH)

# Tools CI installs at these versions; the targets that use them refuse any other.
GOLANGCI_LINT_VERSION := 2.14.0
TRIVY_VERSION         := 0.76.2

# $(call require,<tool>,<version>,<command printing its version>)
require = @out="$$($(3) 2>&1)"; echo "$$out" | grep -Eq '(^|[^0-9.])$(subst .,\.,$(2))([^0-9.]|$$)' || \
	{ echo "$(1) $(2) is required; found: $$(echo "$$out" | head -1)"; exit 1; }

# The web app's bundle (webapp/), embedded into the binary: build and dist fail without it.
WEBAPP    := webapp
BUNDLE    := internal/console/server/ui/static/index.html
GO_BUILD  := CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)"
BUNDLE_OK := @test -f $(BUNDLE) || { echo 'the web app bundle is missing: run make webapp/build'; exit 1; }

.PHONY: webapp compile build serve dist sbom scan lint test cover release-check release-assets

webapp:
	$(MAKE) -C ../webapp build

# bin/sauron without the bundle: the embedded web app is the placeholder page. Needs no Bun.
compile:
	$(GO_BUILD) -o bin/$(APP_NAME) ./cmd

build: $(WEBAPP)
	$(BUNDLE_OK)
	$(GO_BUILD) -o bin/$(APP_NAME) ./cmd

# Builds bin/sauron and runs it with no command, so it serves the web app. CONFIGURATION_FILE,
# when set, is passed as --config; SAURON_HOME, when set, is the app's home. A
# relative path is read from the repo root, where make runs; one under ~/ is kept as it is.
repo_path = $(if $(filter /% ~/%,$(1)),$(1),$(abspath ../$(1)))
serve: build
	$(if $(SAURON_HOME),SAURON_HOME='$(call repo_path,$(SAURON_HOME))') ./bin/$(APP_NAME) $(if $(CONFIGURATION_FILE),--config '$(call repo_path,$(CONFIGURATION_FILE))')

# The binary for one platform, bin/<GOOS>_<GOARCH>/sauron. It is static (no cgo), so a
# Linux binary runs on any distribution of its architecture.
dist: $(WEBAPP)
	$(BUNDLE_OK)
	GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO_BUILD) -o bin/$(GOOS)_$(GOARCH)/$(APP_NAME) ./cmd

# The bill of materials of one platform's binary, as CycloneDX JSON: the Go modules
# compiled into it, read from the build information Go embeds (kept by -s -w). An SBOM that
# lists no Go module fails, so the gate never passes on nothing.
SBOM := sbom/$(APP_NAME)-$(VERSION)-$(GOOS)_$(GOARCH).cdx.json

sbom: dist
	$(call require,trivy,$(TRIVY_VERSION),trivy --version)
	@mkdir -p sbom
	trivy rootfs --quiet --format cyclonedx --output $(SBOM) bin/$(GOOS)_$(GOARCH)/$(APP_NAME)
	@grep -q '"pkg:golang/' $(SBOM) || { echo '$(SBOM) lists no Go module'; exit 1; }
	@echo "$(SBOM)"

# Fails on a known HIGH or CRITICAL vulnerability in that platform's SBOM.
scan: sbom
	trivy sbom --quiet --severity HIGH,CRITICAL --exit-code 1 --ignorefile ../.trivyignore.yaml $(SBOM)

# A release tag TAG is v<package.json version> on a commit of main; it needs origin/main fetched.
release-check:
	@test "$(TAG)" = "v$(PKG_VERSION)" || { echo "tag $(TAG) is not v$(PKG_VERSION), cli/package.json's version"; exit 1; }
	@git merge-base --is-ancestor HEAD origin/main || { echo "tag $(TAG) is not on main"; exit 1; }

# release/: every bin/<GOOS>_<GOARCH>/sauron as sauron-<VERSION>-<GOOS>_<GOARCH>, the SBOMs of
# sbom/ of that VERSION, and SHA256SUMS over them. Fails without a binary or an SBOM.
release-assets:
	@rm -rf release && mkdir release
	@ls bin/*_*/$(APP_NAME) sbom/$(APP_NAME)-$(VERSION)-*.cdx.json >/dev/null
	for f in bin/*_*/$(APP_NAME); do t=$$(basename $$(dirname $$f)); install -m 0755 $$f release/$(APP_NAME)-$(VERSION)-$$t; done
	cp sbom/$(APP_NAME)-$(VERSION)-*.cdx.json release/
	cd release && sha256sum * > SHA256SUMS

lint:
	$(call require,golangci-lint,$(GOLANGCI_LINT_VERSION),golangci-lint version)
	golangci-lint run ./...
	@! grep -rnE 'is implemented by|is the testify mock of|implements `|implements [A-Z][A-Za-z.]*\.' --include='*.go' . || { echo 'comment names the interface it implements; delete it'; exit 1; }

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
