# Sauron documentation site

`docs/` is a [Zola](https://www.getzola.org/) website and release 1 of Sauron's documentation: what Sauron is, what it must do, what it offers, how it is built and why, how it is secured, and how to use and extend it, for seven audiences. Its address is <https://delfimarime.github.io/sauron>, where the `deploy` job publishes it from `main` once GitHub Pages is enabled in the repository settings (source: GitHub Actions); until then that address serves nothing. The rules every page follows are in [CONSTITUTION.md](CONSTITUTION.md); the vocabulary the pages use is the root README's [Glossary](../README.md#glossary).

## Layout

```
docs/
├── config.toml           base_url, theme, taxonomies, search, link checker, [extra] mode, github and product_version
├── Makefile              the docs/* targets (see Commands)
├── themes/tanuki/        the Tanuki theme, vendored unmodified (see The theme)
├── templates/            base.html and partials/sidebar.html (shadow Tanuki's), page.html, landing.html;
│                         Tera components: macros.html (the templates'), shortcodes/{ref,deep,callout,takeaways,diagram}.html (content's)
├── sass/site.scss        additions to Tanuki's styles
├── content/              the pages (see Content)
├── diagrams/             model.puml, style.puml and one <view>.puml per diagram
├── static/diagrams/      the rendered SVGs, committed
├── vocabulary/           gitlab.yaml, github.yaml: credential-free configurations for `sauron vocabulary`
└── scripts/              check.py (the checker) and check_test.py
```

Generated and git-ignored: `public/` (the built site), `static/vocabulary/` (the vocabulary pages), `data/vocabulary/` (the vocabulary documents) and `scripts/__pycache__/` (the bytecode Python writes for the checker's tests).

## Commands

Run them from the repo root (see the root README's [Commands](../README.md#commands)).

```sh
make docs/build        # the site into docs/public/, drafts left out
make docs/serve        # the site on a local server with the drafts, rebuilt on each change
make docs/check        # check_test.py, then check.py, then zola check
make docs/diagrams     # every view in diagrams/ to static/diagrams/<view>.svg (needs Docker)
make docs/vocabulary   # builds the CLI, then the four vocabulary pages and documents
```

`build`, `serve` and `check` refuse any Zola but the pinned one. `ZOLA` names the binary when the pinned one is not `zola` on the `PATH`: `make docs/build ZOLA=/path/to/zola-0.23.6`.

`python3 docs/scripts/check.py` runs rules R1 to R17 and takes `--only R5,R6` (those rules only), `--list-ids` (every defined ID, one per line) and `--complete` (adds R4: every functional requirement is linked from a feature, every quality requirement from a feature, control or ADR; `make docs/check` runs without it). R4 runs only with `--complete`, so its rules are named as `--complete --only R4,R7`. The checker's tests run alone from `docs/`: `python3 -m unittest scripts/check_test.py`.

## Pinned versions

| Tool | Pin | Used by |
|---|---|---|
| Zola | `0.23.6` (`ZOLA_VERSION` in `docs/Makefile`, and `zola@…` in the `check` and `build` jobs of `.github/workflows/docs.yaml`) | `build`, `serve`, `check` |
| Tanuki theme | `raskell-io/tanuki` at `ef090fa62d255fb0c12d407a84ebecc85d7a2793` (MIT, `min_version = "0.23.0"`), in `themes/tanuki/` | every page |
| PlantUML | `plantuml/plantuml:1.2026.10@sha256:2cf2f097652701319e29b9e6a809e68d4ddb06fbeeb696705c097da8fa6d0507` (`PLANTUML_IMAGE` in `docs/Makefile`) | `diagrams`: one image renders the same bytes on every machine |
| C4-PlantUML | `2.14.0`, the standard library bundled in that image (each view's `!include <C4/…>`) | every view |
| Python | 3.11 or later, standard library only (`tomllib`) | `check` |

The actions in `.github/workflows/docs.yaml` are pinned by SHA there.

## The theme

`themes/tanuki/` holds five paths of Tanuki at the pinned commit, unmodified: `LICENSE`, `theme.toml`, `templates/`, `sass/` and `static/`. Nothing else of that repository is copied. `config.toml` sets `mode = "docs"`.

| File in `templates/` | What it does |
|---|---|
| `base.html` | Tanuki's `base.html` at the pinned commit without its two JSON-LD blocks, which name another site as the publisher of every page |
| `partials/sidebar.html` | Shadows Tanuki's partial with the navigation below, keeping its markup and class names so Tanuki's `navigation.js` still works |
| `page.html` | Extends Tanuki's `page.html`: `block head` links `site.css`; `block content` prints the title, chips, lead, related box and body, then the Verification section of a `verified` requirement, a view's element table, or what a page's `listing` names |
| `landing.html` | The landing page (`content/_index.md`): title, lead and body |

`base.html` and `partials/sidebar.html` are derived from Tanuki's files of the same name at the pinned commit; an upgrade of the theme re-derives both from the new commit. Kept as Tanuki ships them: the on-page table of contents, prev/next within a section, search (`search_index.en.js`, elasticlunr), the light and dark themes and their toggle, and the Geist fonts served from the site.

**Navigation.** The sidebar lists the root pages as links, then each section as a heading that is not a link, with its pages and its subsections as collapsible groups, open when they hold the current page. A record's entry is its title; the catalogue is the index by ID. A section or subsection with no published page is left out. Pages are in `weight` order; every section sorts its pages by weight (`sort_by = "weight"`), so prev/next follows weight too.

**Sections render no page.** A section `_index.md` below the root has exactly these keys and no body:

```toml
+++
title = "Architecture"
weight = 3
sort_by = "weight"
render = false                           # Zola writes no page for the section, and the sitemap omits it
redirect_to = "architecture/context/"    # the section's first page; keeps the section out of the search index
+++
```

## Content

The release-1 layout. A file exists once its page is written.

```
content/
├── _index.md            the landing page
├── story.md             the problem, what Sauron does, one run end to end
├── mental-model.md      one diagram and the concepts
├── who-this-is-for.md   per audience, what they find and where to start
├── requirements/        catalogue.md (every requirement in one table), functional/req-f-NNN.md, quality/nfr-<q>-NNN.md
├── features/            feat-01.md to feat-05.md
├── architecture/        context.md (System context, C1);
│                        containers/ overview.md (C2), then one page per container Sauron owns: sauron-cli.md,
│                        sauron-plugin.md, vocabulary-page.md, report-directory.md, container-runtime.md;
│                        components/ (C3): cli-run-pipeline.md, cli-integration.md, plugin-host.md, plugin-sdk.md
├── decisions/           adr-NNNN.md
├── security/            threat-model.md (every threat in one table), trust-boundaries.md, known-gaps.md, reporting.md,
│                        threats/thr-NNN.md, controls/ctl-NNN.md
├── use/                 guides for operators
├── extend/              guides for plugin authors
├── quality/             integration-tests/ test-plan.md (the cases), coverage.md (what they verify and what they miss);
│                        CI pipeline, engineering rules (links to the CONSTITUTION files)
└── project/             status, contributing
```

A record's file name is its ID in lower case, so an ID gives its file: `ADR-0011` is `decisions/adr-0011.md`. An element and a test case have no page of their own: the page that defines them is in the File column, and the anchor is their ID.

| ID | Scheme | File |
|---|---|---|
| Functional requirement | `REQ-F-NNN` | `requirements/functional/req-f-NNN.md` |
| Quality requirement | `NFR-<q>-NNN`, `<q>` one of `SEC` `OBS` `REL` `PRF` `PRT` `USE` `MNT` `SUP` | `requirements/quality/nfr-<q>-NNN.md` |
| Feature | `FEAT-NN` | `features/feat-NN.md` |
| ADR | `ADR-NNNN` | `decisions/adr-NNNN.md` |
| Threat | `THR-NNN` | `security/threats/thr-NNN.md` |
| Control | `CTL-NNN` | `security/controls/ctl-NNN.md` |
| Element | `ctx.<name>`, `ctr.<name>`, `cmp.<view>.<name>` with `<view>` one of `run` `int` `host` `sdk`; characters `[a-z0-9.]`, so a multi-word name is joined without a separator (`ctx.pluginauthor`, alias `ctx_pluginauthor`) | the view at its level: `ctx.` in `architecture/context.md`, `ctr.` in `architecture/containers/overview.md`, `cmp.run.` `cmp.int.` `cmp.host.` `cmp.sdk.` in `architecture/components/{cli-run-pipeline,cli-integration,plugin-host,plugin-sdk}.md` |
| Test case | `ITC-NNN` | `[[extra.cases]]` of `quality/integration-tests/test-plan.md` |

## Front matter

Every page has `title` (on one line), `description` (the lead, rendered large, 20 to 240 characters), `weight`, optionally `draft = true` at the top level, and:

```toml
[extra]
kind     = "narrative"   # narrative | requirement | feature | view | adr | threat | control
audience = ["operator"]  # 1+ of: non-technical product-manager product-owner operator developer plugin-author security
level    = "detail"      # overview | detail | reference
```

| Kind | `[extra]` adds | `[taxonomies]`: the links written on this page |
|---|---|---|
| narrative | `listing`, what is generated under the body: `requirements` on `requirements/catalogue.md`, `threats` on `security/threat-model.md`, `cases` on `quality/integration-tests/test-plan.md` (with its `[[extra.cases]]`, see [Integration tests](#integration-tests)), `coverage` on `quality/integration-tests/coverage.md` | none |
| requirement | `id`, `area`, `priority` (must, should, could, unset), `status` (verified, implemented; the rule is in [CONSTITUTION.md](CONSTITUTION.md#requirements)) | none |
| feature | `id`; `slug` at the top level gives the URL | `requirements` (1+), `elements` (1+) |
| view | `view` (c1, c2, c3, sequence, state, dfd), `diagram`; on a view that defines elements (System context, Containers > Overview, the four Components pages), `[[extra.elements]]` tables with `id`, `name`, `type`, `role`, and optionally `details` (inline Markdown, the technology first), `source` (a README anchor) and `page` (the content path of the element's own page, for the five containers Sauron owns) | none |
| adr | `id`, `status` (proposed, accepted, deprecated, superseded), `date`, `dated_by` (commit, writing), `supersedes`, `rules` | `requirements`, `elements` (1+) |
| threat | `id`, `boundary` (TB-1 to TB-5), `stride` (S, T, R, I, D, E), `status` (mitigated, partially-mitigated, accepted-gap); `likelihood` and `impact` (low, medium, high) only when the user rates the threat | `elements` (1+) |
| control | `id`, `status` (implemented, partial) | `threats` (1+), `requirements`, `elements` (1+: the components that implement it) |

- `rules` and an element's `source` hold repository-relative paths to a `.md` or `.proto` file, optionally with an anchor (`cli/README.md#report-directory`); the templates render them as `<github>/blob/main/<path>`, `<github>` being `[extra] github` in `config.toml`.
- The root `_index.md` sets `template = "landing.html"`. A section `_index.md` below the root has the keys of [The theme](#the-theme) only.
- The taxonomies (`requirements`, `elements`, `threats`) render no page; the templates read them to generate the other side of each link: "Delivered by", "Decided in" and "Controls" on the target, "Superseded by" on a replaced ADR, and "Linked from:", the last line of an element's Details cell in a view's element table.
- The trust boundaries: TB-1 the operator's host and inputs into the `sauron` process; TB-2 `sauron` and a plugin process; TB-3 `sauron` and the Git hosts and engines; TB-4 `sauron` and downloaded content; TB-5 `sauron` and its outputs.
- `product_version` in `config.toml` is shown in every footer and must equal `version` in [cli/package.json](../cli/package.json), because Zola cannot read a file outside the site; `check.py` (R10) fails when they differ.

## Components in content

Zola 0.23 has no shortcodes: a page calls the Tera components of `templates/shortcodes/`.

| Call | Renders |
|---|---|
| `{{ <ref id="ADR-0011" /> }}` | The record's title, a test case's or an element's name, linked to its page: a record's own page, `quality/integration-tests/test-plan/#ITC-NNN` for a case, an element's `page` when it has one, else its defining view at `#<id>`. The ID is not printed; an unknown ID fails the build |
| `{% <deep title="For engineers"> %}…{% </deep> %}` | A collapsed block |
| `{% <callout kind="note"> %}…{% </callout> %}` | An aside; `kind` is one of `note`, `warning`, `security`; another fails the build |
| `{% <takeaways> %}…{% </takeaways> %}` | At most three bullets; a fourth fails the build. Narrative and feature pages only, never a view |
| `{{ <diagram src="c1-context" alt="…" /> }}` | `static/diagrams/<src>.svg` inlined, with an "Open full size" link |

## Adding a page

Copy the exemplar of its kind, give it the next free ID of its scheme, and run `make docs/check`.

| Kind | Exemplar | Then |
|---|---|---|
| requirement | `requirements/functional/req-f-001.md`, `requirements/quality/nfr-sec-001.md` | `status = "implemented"`, unless a test case of the test plan lists it (then `verified`); write no Verification section. Link a `REQ-F` from a feature and an `NFR` from a feature, control or ADR, never from itself |
| feature | `features/feat-01.md` | Set `slug`; list the requirements it satisfies and the elements that realise it |
| view | `architecture/context.md` | Add the `.puml` view and render it (see Diagrams); define the elements at that level in `[[extra.elements]]`, or, when it only reuses elements defined elsewhere (`architecture/containers/sauron-cli.md`), write the Elements table in Markdown with the same four columns and each element by `ref` |
| adr | `decisions/adr-0011.md` | Date it from the introducing commit (`git log --reverse --date=short --format='%ad' -S'<symbol>' -- <path> \| head -1`, `dated_by = "commit"`), otherwise the writing date (`dated_by = "writing"`); keep it `draft = true` until its alternatives are written |
| threat | `security/threats/thr-001.md` | Name the boundary and the elements; with no control, `status = "accepted-gap"` and a line on `security/known-gaps.md` |
| control | `security/controls/ctl-001.md` | List the threats it mitigates (1+) and the components that implement it in `elements` (1+) |
| test case | `ITC-001` in `quality/integration-tests/test-plan.md` | Add an `[[extra.cases]]` table with the next free `ITC` ID; set `status = "verified"` on each requirement it lists |
| narrative | `story.md` | Kind `narrative`; a takeaways block unless the level is `reference` |

A new section needs its `_index.md` in the form of [The theme](#the-theme); a new ID scheme also needs a branch in the `path` component of `templates/macros.html`, which maps an ID to its page, and its entry in `SCHEMES` of `scripts/check.py` (an element prefix: `ELEMENT_ID` and `ELEMENT_FILES`, the page that defines it; a taxonomy value: `TAXONOMY_PREFIX`).

## Integration tests

Quality > Integration tests holds two `narrative` pages at level `reference`. Their bodies are written by hand; `page.html` generates the rest from the test plan's cases.

| Page | `listing` | Written | Generated under the body |
|---|---|---|---|
| `test-plan.md` | `cases` | `## Approach`, `## Environment` | `## Cases`, grouped by command (`version`, `validate`, `run`): each case's name, its ID, Given, When, Then and the requirements it verifies by name, anchored at its ID |
| `coverage.md` | `coverage` | what `verified` and `implemented` mean; `## What no case reaches` | `## Summary` (verified of all, functional and quality); `## Matrix` (each verified requirement and its cases); `## Requirements no case verifies` |

A case is a table of `[[extra.cases]]` in `test-plan.md`, its `id` and `name` first:

```toml
[[extra.cases]]
id = "ITC-006"
name = "A run of a book writes its report"
command = "run"                      # version | validate | run | vocabulary
given = "a book of two feature files, …"
when = "you run `sauron run` on the book …"
then = ["it exits non-zero", "…"]    # 1+ lines
requirements = ["REQ-F-001", "…"]    # defined requirement IDs; may be empty
```

The cases are the one source of "test case verifies requirement": the Verification section of a `verified` requirement and the Coverage tables are generated from `requirements`. How a case is written is in [CONSTITUTION.md](CONSTITUTION.md#test-cases).

## Diagrams

`diagrams/model.puml` defines every C4 element once, as one procedure per element (`!procedure $ctr_cli()` wrapping `Container(ctr_cli, …)`); the alias is the element ID with dots as underscores. The model is by role: an element is what a system or container does for Sauron, and the products that play the role are its technology label (the Git Repository Server is GitHub or GitLab). `style.puml` holds the shared skinparams and boundary tags. A view includes both, calls the elements it shows, writes its own `Rel` lines and draws its legend inside the diagram (`SHOW_LEGEND()`).

| View | Shows | Page |
|---|---|---|
| `c1-context` | Sauron and the people and systems around it | Architecture > System context |
| `c2-containers` | Sauron and the foreign systems it touches, opened into containers, each in its system's boundary | Containers > Overview |
| `c2-sauron-cli`, `c2-sauron-plugin`, `c2-vocabulary-page`, `c2-report-directory`, `c2-container-runtime` | one container Sauron owns and what it relates to | the container's page under Containers |
| `seq-run`, `seq-step`, `state-drain` | a run, a step, drain and cancel | Containers > Sauron CLI |
| `seq-plugin-call` | a plugin call: launch, settings, configure, a step | Containers > Sauron plugin |
| `c3-cli-run-pipeline`, `c3-cli-integration`, `c3-plugin-host`, `c3-plugin-sdk` | the components of one package group | its page under Components |
| `concepts` | the concepts the other pages use | Mental model |

`make docs/diagrams` renders every `.puml` except `model.puml` and `style.puml` with `-tsvg -nometadata` into `static/diagrams/`, and the SVGs are committed beside their sources. A page shows a view with the `diagram` component.

## Vocabulary

`make docs/vocabulary` builds `cli/bin/sauron`, then runs `sauron vocabulary` for each configuration in `vocabulary/` (`gitlab`, `github`) and each engine (`ci`, `argo`): `--format html` into `static/vocabulary/<repository>-<engine>/index.html` and `--format yaml` into `data/vocabulary/<repository>-<engine>.yaml`. The configurations hold no token and no plugin; what the command does is in [cli/README.md](../cli/README.md#the-vocabulary). `content/use/vocabulary.md` links the four pages. Nothing generated is committed, because the documents carry the commit hash.

## Workflow

1. Change pages, templates or views; render the diagrams after a `.puml` change and commit the SVGs with it.
2. `make docs/serve` to read the result, drafts included; `make docs/check` before committing.
3. CI: when `ci.yaml` calls `docs.yaml` is in the root README's [CI](../README.md#ci). Its jobs: `check` (`make docs/check`), `diagrams` (`make docs/diagrams`, then `git status --porcelain docs/static/diagrams` must print nothing, so a stale or uncommitted SVG fails; an SVG with no `.puml` fails R9 of `check`), `build` (`make docs/vocabulary docs/build`, uploaded as the Pages artifact) and, on `main` only, `deploy` to the `github-pages` environment, one deployment at a time (concurrency group `pages`). The deploy fails until GitHub Pages is enabled in the repository settings with GitHub Actions as its source, which is the repository owner's step.
