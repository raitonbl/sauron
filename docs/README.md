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
make docs/check        # check_test.py, then check.py --complete, then zola check
make docs/diagrams     # every view in diagrams/ to static/diagrams/<view>.svg (needs Docker)
make docs/vocabulary   # builds the CLI, then the four vocabulary pages and documents
```

`build`, `serve` and `check` refuse any Zola but the pinned one. `ZOLA` names the binary when the pinned one is not `zola` on the `PATH`: `make docs/build ZOLA=/path/to/zola-0.23.6`.

`python3 docs/scripts/check.py` runs rules R1 to R17 and takes `--only R5,R6` (those rules only), `--list-ids` (every defined ID, one per line) and `--complete` (adds R4: every functional requirement is linked from a feature, every non-functional requirement from a feature, control or ADR). `make docs/check` passes `--complete`, so a requirement nothing delivers fails it. R4 runs only with `--complete`, so its rules are named as `--complete --only R4,R7`. The checker's tests run alone from `docs/`: `python3 -m unittest scripts/check_test.py`.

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
| `page.html` | Extends Tanuki's `page.html`: `block head` links `site.css`; `block content` prints the title, chips, lead, related box and body, then a requirement's acceptance criteria, the Acceptance of a feature that lists criteria, a view's element table, or the table a page's `listing` names |
| `landing.html` | The landing page (`content/_index.md`): title, lead and body |

`base.html` and `partials/sidebar.html` are derived from Tanuki's files of the same name at the pinned commit; an upgrade of the theme re-derives both from the new commit. Kept as Tanuki ships them: the on-page table of contents, prev/next within a section, search (`search_index.en.js`, elasticlunr), the light and dark themes and their toggle, and the Geist fonts served from the site.

**Navigation.** The sidebar lists the root pages as links, then each section as a heading that is not a link, with its pages and its subsections as collapsible groups, open when the current page's path starts with theirs. A group holds its pages and its own subsections, nested one level more: three levels at most (Requirements > Non-functional > Quality attributes). A nested group's heading is not a link, except where a page has the group's path: then the heading opens that page, and the page is not listed again (Containers > Sauron CLI opens the Sauron CLI page, its workflows beneath it). A record's entry is its title; the catalogue is the index by ID. A section or subsection with no published page at any depth is left out. Pages are in `weight` order; every section sorts its pages by weight (`sort_by = "weight"`), so prev/next follows weight, within one section: a container page leads to its sibling containers, and its `## Workflows` list leads down.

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

**A section that shares its path with a page.** `architecture/containers/sauron-cli/_index.md` and `sauron-plugin/_index.md` sit beside the pages `sauron-cli.md` and `sauron-plugin.md` and hold their workflow pages. They have the same five keys, `redirect_to` their own path (`architecture/containers/sauron-cli/`), and render nothing: Zola writes the container page at that URL and the workflow pages beneath it, and the sidebar draws the container page as the group's heading. Only these two sections share a path with a page.

## Content

The release-1 layout. A file exists once its page is written.

```
content/
├── _index.md            the landing page
├── story.md             the problem, what Sauron does, one run end to end
├── mental-model.md      one diagram and the concepts
├── who-this-is-for.md   per audience, what they find and where to start
├── requirements/        catalogue.md (every requirement in one table), functional/req-f-NNN.md,
│                        non-functional/ quality-attributes/nfr-<q>-NNN.md, constraints/nfr-<q>-NNN.md
├── features/            feat-01.md to feat-05.md
├── architecture/        context.md (System context, C1);
│                        containers/ overview.md (C2), then one page per container Sauron owns: sauron-cli.md,
│                        sauron-plugin.md, vocabulary-page.md, report-directory.md, container-runtime.md;
│                        containers/sauron-cli/ (its workflows, C3): running-a-book.md, executing-a-step.md,
│                        hosting-plugins.md, drain-and-cancel.md;
│                        containers/sauron-plugin/ (its workflow, C3): serving-a-plugin-call.md
├── decisions/           adr-NNNN.md
├── security/            threat-model.md (every threat in one table), trust-boundaries.md, known-gaps.md, reporting.md,
│                        threats/thr-NNN.md, controls/ctl-NNN.md
├── use/                 guides for operators: first-run.md, commands.md, language.md, books-and-groups.md, configuration.md,
│                        report-directory.md, vocabulary.md (links the generated vocabulary pages), telemetry.md
├── extend/              guides for plugin authors: concepts.md, minimal-plugin.md, sentences.md, settings.md, protocol.md,
│                        versioning.md
└── project/             status.md, contributing.md (which README holds a fact and which CONSTITUTION a rule), ci-pipeline.md,
                         roadmap.md (the planned work the user names)
```

A record's file name is its ID in lower case, so an ID gives its file: `ADR-0011` is `decisions/adr-0011.md`. An element and an acceptance criterion have no page of their own: the page that defines them is in the File column, and the anchor is their ID.

| ID | Scheme | File |
|---|---|---|
| Functional requirement | `REQ-F-NNN` | `requirements/functional/req-f-NNN.md` |
| Non-functional requirement, quality attribute | `NFR-<q>-NNN`, `<q>` one of `SEC` `OBS` `REL` `PRF` `MNT` | `requirements/non-functional/quality-attributes/nfr-<q>-NNN.md` |
| Non-functional requirement, constraint | `NFR-<q>-NNN`, `<q>` one of `PRT` `SUP` | `requirements/non-functional/constraints/nfr-<q>-NNN.md` |
| Acceptance criterion | `<requirement ID>.<n>`, `n` from 1 (`REQ-F-008.2`) | `[[extra.criteria]]` of its requirement's page |
| Feature | `FEAT-NN` | `features/feat-NN.md` |
| ADR | `ADR-NNNN` | `decisions/adr-NNNN.md` |
| Threat | `THR-NNN` | `security/threats/thr-NNN.md` |
| Control | `CTL-NNN` | `security/controls/ctl-NNN.md` |
| Element | `ctx.<name>`, `ctr.<name>`, `cmp.<view>.<name>` with `<view>` one of `run` `int` `host` `sdk`; characters `[a-z0-9.]`, so a multi-word name is joined without a separator (`ctx.pluginauthor`, alias `ctx_pluginauthor`) | the view at its level: `ctx.` in `architecture/context.md`, `ctr.` in `architecture/containers/overview.md`, `cmp.run.` `cmp.int.` `cmp.host.` in `architecture/containers/sauron-cli/{running-a-book,executing-a-step,hosting-plugins}.md`, `cmp.sdk.` in `architecture/containers/sauron-plugin/serving-a-plugin-call.md` |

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
| narrative | `listing`, the table generated under the body: `requirements` on `requirements/catalogue.md`, `threats` on `security/threat-model.md` | none |
| requirement | `id`, `area`, `priority` (must, should, could, unset), then 1+ `[[extra.criteria]]` tables (below); no `status` | none |
| feature | `id`; `slug` at the top level gives the URL; optionally `acceptance`, the IDs of the criteria it is accepted by, each a criterion of a requirement it lists | `requirements` (1+), `elements` (1+) |
| view | `view` (c1, c2, c3, sequence, state, dfd), `diagram`; on a view that defines elements (System context, Containers > Overview, the four workflow pages with a C3 view), `[[extra.elements]]` tables with `id`, `name`, `type`, `role`, and optionally `details` (inline Markdown, the technology first), `source` (a README anchor) and `page` (the content path of the element's own page, for the five containers Sauron owns) | none |
| adr | `id`, `status` (proposed, accepted, deprecated, superseded), `date`, `dated_by` (commit, writing), `supersedes`, `rules` | `requirements`, `elements` (1+) |
| threat | `id`, `boundary` (TB-1 to TB-5), `stride` (S, T, R, I, D, E), `status` (mitigated, partially-mitigated, accepted-gap); `likelihood` and `impact` (low, medium, high) only when the user rates the threat | `elements` (1+) |
| control | `id`, `status` (implemented, partial) | `threats` (1+), `requirements`, `elements` (1+: the components that implement it) |

A requirement's description is its EARS statement, and its acceptance criteria are data:

```toml
[extra]
kind = "requirement"
audience = ["product-owner", "operator", "developer"]
level = "detail"
id = "REQ-F-008"
area = "run"
priority = "unset"

[[extra.criteria]]
id = "REQ-F-008.1"                         # first key: the requirement's ID and a number, increasing
given = "a feature file whose scenario passes"
when = "`sauron run` ends"
then = "it exits zero"                     # one observable outcome; inline Markdown; no final period
```

A criterion has exactly these four keys, each a non-empty string, and reads "Given {given}, when {when}, then {then}." `page.html` renders the criteria under the body as `## Acceptance criteria` (`id="acceptance"`), one block per criterion anchored at its ID, with its ID as a chip. On a feature with `acceptance`, it renders `## Acceptance` (`id="acceptance"`): each listed criterion's sentence, linked to it.

- `rules` and an element's `source` hold repository-relative paths to a `.md` or `.proto` file, optionally with an anchor (`cli/README.md#report-directory`); the templates render them as `<github>/blob/main/<path>`, `<github>` being `[extra] github` in `config.toml`.
- The root `_index.md` sets `template = "landing.html"`. A section `_index.md` below the root has the keys of [The theme](#the-theme) only.
- The taxonomies (`requirements`, `elements`, `threats`) render no page; the templates read them to generate the other side of each link: "Delivered by", "Decided in" and "Controls" on the target, "Superseded by" on a replaced ADR, and "Linked from:", the last line of an element's Details cell in a view's element table.
- The catalogue's "Delivered by" cell lists the features that list the requirement. For a requirement no feature lists, it shows what R4 accepts for it, under the label the requirement's own page uses: `Controls:` and its controls, else `Decided in:` and its ADRs. No cell is empty.
- The trust boundaries: TB-1 the operator's host and inputs into the `sauron` process; TB-2 `sauron` and a plugin process; TB-3 `sauron` and the Git hosts and engines; TB-4 `sauron` and downloaded content; TB-5 `sauron` and its outputs. A threat's `boundary` renders as a link, in its related box and in the Boundary column of the threat table, to that boundary's heading on `security/trust-boundaries.md`: the five headings there carry the ids `{#tb-1}` to `{#tb-5}`, the boundary's ID in lower case.
- `product_version` in `config.toml` is shown in every footer and must equal `version` in [cli/package.json](../cli/package.json), because Zola cannot read a file outside the site; `check.py` (R10) fails when they differ.

## Components in content

Zola 0.23 has no shortcodes: a page calls the Tera components of `templates/shortcodes/`.

| Call | Renders |
|---|---|
| `{{ <ref id="ADR-0011" /> }}` | The record's title or an element's name, linked to its page: a record's own page; for a criterion (`REQ-F-008.2`), "<requirement title>, criterion <n>" linked to `#<id>` on its requirement's page; an element's `page` when it has one, else its defining view at `#<id>`. The ID is not printed; an unknown ID, or a criterion its requirement does not define, fails the build |
| `{% <deep title="For engineers"> %}…{% </deep> %}` | A collapsed block |
| `{% <callout kind="note"> %}…{% </callout> %}` | An aside; `kind` is one of `note`, `warning`, `security`; another fails the build |
| `{% <takeaways> %}…{% </takeaways> %}` | At most three bullets; a fourth fails the build. Narrative and feature pages only, never a view |
| `{{ <diagram src="c1-context" alt="…" /> }}` | `static/diagrams/<src>.svg` inlined, with an "Open full size" link |

## Adding a page

Copy the exemplar of its kind, give it the next free ID of its scheme, and run `make docs/check`.

| Kind | Exemplar | Then |
|---|---|---|
| requirement | `requirements/functional/req-f-001.md`, `requirements/non-functional/quality-attributes/nfr-sec-001.md`, `requirements/non-functional/constraints/nfr-prt-001.md` | File an `NFR` in the folder of its set (its `<q>`); write the statement as `description` and 1+ `[[extra.criteria]]`, numbered from 1; write no Acceptance section and no link list. Link a `REQ-F` from a feature and an `NFR` from a feature, control or ADR, never from itself |
| feature | `features/feat-01.md` | Set `slug`; list the requirements it satisfies and the elements that realise it, and in `acceptance` the criteria it is accepted by |
| view | `architecture/context.md` | Add the `.puml` view and render it (see Diagrams); define the elements at that level in `[[extra.elements]]`, or, when it only reuses elements defined elsewhere (`architecture/containers/sauron-cli.md`), write the Elements table in Markdown with the same four columns and each element by `ref` |
| workflow page | `architecture/containers/sauron-cli/running-a-book.md` | Put it in its container's section (`containers/<container>/`); kind `view`, `view = "c3"` and its C3 view as `diagram`, its sequence under `## The sequence`, its components in `[[extra.elements]]` (the shape is in [CONSTITUTION.md](CONSTITUTION.md#views)); add a line for it to the container page's `## Workflows`. A container's first workflow page also needs the section `_index.md` of [The theme](#the-theme) |
| adr | `decisions/adr-0011.md` | Date it from the introducing commit (`git log --reverse --date=short --format='%ad' -S'<symbol>' -- <path> \| head -1`, `dated_by = "commit"`), otherwise the writing date (`dated_by = "writing"`); keep it `draft = true` until its alternatives are written |
| threat | `security/threats/thr-001.md` | Name the boundary and the elements; with no control, `status = "accepted-gap"` and a line on `security/known-gaps.md` |
| control | `security/controls/ctl-001.md` | List the threats it mitigates (1+) and the components that implement it in `elements` (1+) |
| narrative | `story.md` | Kind `narrative`; a takeaways block unless the level is `reference` |

A new section needs its `_index.md` in the form of [The theme](#the-theme); a new ID scheme also needs a branch in the `path` component of `templates/macros.html`, which maps an ID to its page, and its entry in `SCHEMES` of `scripts/check.py` (an element prefix: `ELEMENT_ID` and `ELEMENT_FILES`, the page that defines it; a taxonomy value: `TAXONOMY_PREFIX`).

## Diagrams

`diagrams/model.puml` defines every C4 element once, as one procedure per element (`!procedure $ctr_cli()` wrapping `Container(ctr_cli, …)`); the alias is the element ID with dots as underscores. The model is by role: an element is what a system or container does for Sauron, and the products that play the role are its technology label (the Git Repository Server is GitHub or GitLab). `style.puml` holds the shared skinparams, the trust boundary's tag and the fills of the foreign elements (`external_system`, `external_container`), darker than C4-PlantUML's so that their white text has a contrast of 4.5 to 1 or more. A C4 view includes both, calls the elements it shows, writes its own `Rel` lines and draws its legend inside the diagram (`SHOW_LEGEND()`); a sequence view draws none. Two views are plain PlantUML and include neither, because what they draw is no element of the architecture: `concepts` (the concepts) and `state-drain` (a state diagram of a run's states).

| View | Shows | Page |
|---|---|---|
| `c1-context` | Sauron and the people and systems around it | Architecture > System context |
| `c2-containers` | Sauron and the foreign systems it touches, opened into containers, each in its system's boundary | Containers > Overview |
| `c2-sauron-cli`, `c2-sauron-plugin`, `c2-vocabulary-page`, `c2-report-directory`, `c2-container-runtime` | one container Sauron owns and what it relates to | the container's page under Containers |
| `c3-cli-run-pipeline`, `seq-run` | the components of a run and a run end to end | Sauron CLI > Running a book |
| `c3-cli-integration`, `seq-step` | the components of a step and one step | Sauron CLI > Executing a step |
| `c3-plugin-host`, `seq-plugin-start` | the components that host plugins; launch, settings, configure and close | Sauron CLI > Hosting plugins |
| `state-drain` | drain and cancel | Sauron CLI > Drain and cancel |
| `c3-plugin-sdk`, `seq-plugin-call` | the components of the SDK; one operation, from the matching step to the applied response | Sauron plugin > Serving a plugin call |
| `sec-trust-boundaries` | the five trust boundaries and what crosses each | Security > Trust boundaries |
| `concepts` | the concepts the other pages use | Mental model |

`make docs/diagrams` renders every `.puml` except `model.puml` and `style.puml` with `-tsvg -nometadata` into `static/diagrams/`, and the SVGs are committed beside their sources. A page shows a view with the `diagram` component.

## Vocabulary

`make docs/vocabulary` builds `cli/bin/sauron`, then runs `sauron vocabulary` for each configuration in `vocabulary/` (`gitlab`, `github`) and each engine (`ci`, `argo`): `--format html` into `static/vocabulary/<repository>-<engine>/index.html` and `--format yaml` into `data/vocabulary/<repository>-<engine>.yaml`. The configurations hold no token and no plugin; what the command does is in [cli/README.md](../cli/README.md#the-vocabulary). `content/use/vocabulary.md` links the four pages. Nothing generated is committed, because the documents carry the commit hash.

## Workflow

1. Change pages, templates or views; render the diagrams after a `.puml` change and commit the SVGs with it.
2. `make docs/serve` to read the result, drafts included; `make docs/check` before committing.
3. CI: when `ci.yaml` calls `docs.yaml` is in the root README's [CI](../README.md#ci). Its jobs: `check` (`make docs/check`), `diagrams` (`make docs/diagrams`, then `git status --porcelain docs/static/diagrams` must print nothing, so a stale or uncommitted SVG fails; an SVG with no `.puml` fails R9 of `check`), `build` (`make docs/vocabulary docs/build`, uploaded as the Pages artifact) and, on `main` only, `deploy` to the `github-pages` environment, one deployment at a time (concurrency group `pages`). The deploy fails until GitHub Pages is enabled in the repository settings with GitHub Actions as its source, which is the repository owner's step.
