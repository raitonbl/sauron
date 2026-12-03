# Bun is pinned here; every target that runs it refuses another version.
BUN_VERSION := 1.4.5
# trivy is pinned here and in cli/Makefile: bump both together.
TRIVY_VERSION := 0.76.2
DIST        := ../cli/internal/console/server/ui/static

FONT_FAMILIES := inter space-grotesk jetbrains-mono
JS_LICENCES   := react react-dom scheduler

# $(call require,<tool>,<version>,<command printing its version>)
require = @out="$$($(3) 2>&1)"; echo "$$out" | grep -Eq '(^|[^0-9.])$(subst .,\.,$(2))([^0-9.]|$$)' || \
	{ echo "$(1) $(2) is required; found: $$(echo "$$out" | head -1)"; exit 1; }

.PHONY: install build lint test dev fixtures preview sbom scan

install:
	$(call require,bun,$(BUN_VERSION),bun --version)
	bun install --frozen-lockfile

# The bundle goes to the CLI, which embeds it. .gitkeep stays so the embed has a directory.
build: install
	mkdir -p $(DIST)
	find $(DIST) -mindepth 1 ! -name .gitkeep -delete
	bun build ./src/index.html --production --public-path / --sourcemap=none --outdir $(DIST)
	mkdir -p $(DIST)/licenses
	$(foreach f,$(FONT_FAMILIES),cp node_modules/@fontsource/$(f)/LICENSE $(DIST)/licenses/$(f)-OFL.txt;)
	$(foreach p,$(JS_LICENCES),cp node_modules/$(p)/LICENSE $(DIST)/licenses/$(p)-MIT.txt;)
	bun test ./tests/bundle.test.ts

# src/api/openapi.ts is generated from the web API's OpenAPI file: lint fails when it is stale.
lint: install
	bun run scripts/openapi-types.ts --check
	bunx tsc --noEmit
	bunx biome ci .

test: install
	bun test src dev scripts

dev: install
	bun run dev/server.ts

fixtures: install
	bun run dev/server.ts --fixtures

preview: build
	bun run dev/server.ts --fixtures --dist

# The web app's bill of materials: the packages the bundle ships, read from bun.lock, which
# leaves out dev dependencies and needs no install.
SBOM := sbom/sauron-webapp.cdx.json

sbom:
	$(call require,trivy,$(TRIVY_VERSION),trivy --version)
	@mkdir -p sbom
	trivy fs --quiet --format cyclonedx --output $(SBOM) bun.lock
	@grep -q '"pkg:npm/' $(SBOM) || { echo '$(SBOM) lists no npm package'; exit 1; }
	@echo "$(SBOM)"

# Fails on a known HIGH or CRITICAL vulnerability in the web app's SBOM.
scan: sbom
	trivy sbom --quiet --severity HIGH,CRITICAL --exit-code 1 --ignorefile ../.trivyignore.yaml $(SBOM)

# make -s print-<VARIABLE> prints a variable, so CI reads tool versions from here.
print-%:
	@echo '$($*)'
