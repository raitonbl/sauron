# Zola as CI installs it; the targets that use it refuse any other version. ZOLA names the binary.
ZOLA         ?= zola
ZOLA_VERSION := 0.23.6

# Every diagram is rendered by this image, so the SVGs are the same bytes on every machine.
PLANTUML_IMAGE := plantuml/plantuml:1.2026.10@sha256:2cf2f097652701319e29b9e6a809e68d4ddb06fbeeb696705c097da8fa6d0507
# model.puml and style.puml are included by the views, not rendered.
VIEWS := $(notdir $(filter-out diagrams/model.puml diagrams/style.puml,$(wildcard diagrams/*.puml)))

SAURON       := ../cli/bin/sauron
REPOSITORIES := gitlab github
ENGINES      := ci argo

# $(call require,<tool>,<version>,<command printing its version>)
require = @out="$$($(3) 2>&1)"; echo "$$out" | grep -Eq '(^|[^0-9.])$(subst .,\.,$(2))([^0-9.]|$$)' || \
	{ echo "$(1) $(2) is required; found: $$(echo "$$out" | head -1)"; exit 1; }

.PHONY: build serve check diagrams vocabulary

build:
	$(call require,zola,$(ZOLA_VERSION),$(ZOLA) --version)
	$(ZOLA) build

serve:
	$(call require,zola,$(ZOLA_VERSION),$(ZOLA) --version)
	$(ZOLA) serve --drafts

check:
	$(call require,zola,$(ZOLA_VERSION),$(ZOLA) --version)
	python3 -m unittest scripts/check_test.py
	python3 scripts/check.py --complete
	$(ZOLA) check

diagrams:
	@mkdir -p static/diagrams
	docker run --rm -v "$(CURDIR)/diagrams:/diagrams:ro" -v "$(CURDIR)/static/diagrams:/out" -w /diagrams \
		$(PLANTUML_IMAGE) -tsvg -nometadata -o /out $(VIEWS)

# The vocabulary of each configuration and engine: a page under static/ and a document under data/,
# both generated (git-ignored), with the CLI built from this tree.
vocabulary:
	$(MAKE) -C ../cli build
	@set -e; for repository in $(REPOSITORIES); do for engine in $(ENGINES); do \
		mkdir -p static/vocabulary/$$repository-$$engine data/vocabulary; \
		echo "vocabulary $$repository-$$engine"; \
		$(SAURON) vocabulary --config vocabulary/$$repository.yaml --engine $$engine --format html static/vocabulary/$$repository-$$engine/index.html; \
		$(SAURON) vocabulary --config vocabulary/$$repository.yaml --engine $$engine --format yaml data/vocabulary/$$repository-$$engine.yaml; \
	done; done
