# Bun is pinned here; every target that runs it refuses another version.
BUN_VERSION := 1.4.5
DIST        := ../cli/internal/server/webapp/static

FONT_FAMILIES := inter space-grotesk jetbrains-mono
JS_LICENCES   := react react-dom scheduler

# $(call require,<tool>,<version>,<command printing its version>)
require = @out="$$($(3) 2>&1)"; echo "$$out" | grep -Eq '(^|[^0-9.])$(subst .,\.,$(2))([^0-9.]|$$)' || \
	{ echo "$(1) $(2) is required; found: $$(echo "$$out" | head -1)"; exit 1; }

.PHONY: install build lint test dev fixtures preview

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

lint: install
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

# make -s print-<VARIABLE> prints a variable, so CI reads tool versions from here.
print-%:
	@echo '$($*)'
