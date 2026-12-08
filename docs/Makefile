# Zola as CI installs it; the targets that use it refuse any other version. ZOLA names the binary.
ZOLA         ?= zola
ZOLA_VERSION := 0.23.6

# Every diagram is rendered by this image, so the SVGs are the same bytes on every machine. CI runs the diagrams job
# in it and sets PLANTUML to its own command; .github/workflows/docs.yaml names the same image, so bump both.
PLANTUML_IMAGE := plantuml/plantuml:1.2026.10@sha256:2cf2f097652701319e29b9e6a809e68d4ddb06fbeeb696705c097da8fa6d0507
# The folder is mounted at its own path, so the command takes the same arguments in and out of the container.
PLANTUML     ?= docker run --rm -v "$(CURDIR):$(CURDIR)" -w "$(CURDIR)/diagrams" $(PLANTUML_IMAGE)
# model.puml and style.puml are included by the views, not rendered.
VIEWS := $(notdir $(filter-out diagrams/model.puml diagrams/style.puml,$(wildcard diagrams/*.puml)))

SAURON       := ../cli/bin/sauron
REPOSITORIES := gitlab github
ENGINES      := ci argo

# $(call require,<tool>,<version>,<command printing its version>)
require = @out="$$($(3) 2>&1)"; echo "$$out" | grep -Eq '(^|[^0-9.])$(subst .,\.,$(2))([^0-9.]|$$)' || \
	{ echo "$(1) $(2) is required; found: $$(echo "$$out" | head -1)"; exit 1; }

.PHONY: build serve check diagrams binary vocabulary reference api skill

# The Language reference loads the vocabulary documents and links the schemas, the Commands and Configuration
# references load the reference documents, and Install the Sauron skill links the skill's zip, so every target that
# runs Zola regenerates all four first.
build: vocabulary reference api skill
	$(call require,zola,$(ZOLA_VERSION),$(ZOLA) --version)
	$(ZOLA) build

serve: vocabulary reference api skill
	$(call require,zola,$(ZOLA_VERSION),$(ZOLA) --version)
	$(ZOLA) serve --drafts

check: vocabulary reference api skill
	$(call require,zola,$(ZOLA_VERSION),$(ZOLA) --version)
	python3 -m unittest scripts/check_test.py
	python3 scripts/check.py --complete
	$(SAURON) validate --config vocabulary/gitlab.yaml --engine ci $(SKILL_EXAMPLE)
	$(ZOLA) check

diagrams:
	@mkdir -p static/diagrams
	cd diagrams && $(PLANTUML) -tsvg -nometadata -o "$(CURDIR)/static/diagrams" $(VIEWS)

# The CLI built from this tree, which writes every generated document the site loads.
binary:
	$(MAKE) -C ../cli compile

# The vocabulary document of each configuration and engine under data/, generated (git-ignored) with the CLI
# built from this tree.
vocabulary: binary
	@set -e; mkdir -p data/vocabulary; for repository in $(REPOSITORIES); do for engine in $(ENGINES); do \
		echo "vocabulary $$repository-$$engine"; \
		$(SAURON) export vocabulary --config vocabulary/$$repository.yaml --engine $$engine --format yaml data/vocabulary/$$repository-$$engine.yaml; \
	done; done

# The commands and the configuration keys under data/reference/, generated (git-ignored) with the CLI built from this
# tree. Neither export reads a configuration.
reference: binary
	@mkdir -p data/reference
	$(SAURON) export commands --format yaml data/reference/commands.yaml
	$(SAURON) export configuration --format yaml data/reference/configuration.yaml

# The Claude skill of skill/ as static/skills/<name>.zip (git-ignored): the example project copied in, metadata.version
# stamped from cli/package.json, fixed timestamps, so the same tree gives the same bytes. check validates the example.
SKILL_EXAMPLE := ../integration-test/testdata/project/smoke
skill:
	python3 scripts/skill.py

# The CLI's schemas under static/api/, generated (git-ignored) from ../cli/api/ as it is, so Zola serves each one at
# its $id.
api:
	rm -rf static/api
	cp -R ../cli/api static/api
