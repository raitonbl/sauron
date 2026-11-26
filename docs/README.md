# Sauron documentation site

`docs/` is a [Zola](https://www.getzola.org/) website and release 1 of Sauron's documentation: what Sauron is, what it must do, what it offers, how it is built and why, how it is secured, and how to use and extend it, for seven audiences. Its address is <https://delfimarime.github.io/sauron>, where the `deploy` job publishes it from `main` once GitHub Pages is enabled in the repository settings (source: GitHub Actions); until then that address serves nothing. The rules every page follows are in [CONSTITUTION.md](CONSTITUTION.md); the vocabulary the pages use is the glossary of the site's own page [Concepts and glossary](https://delfimarime.github.io/sauron/concepts/#glossary) (`content/concepts.md`). The site is also the one home of the user-facing facts: [User-facing facts](#user-facing-facts) names the page that holds each.

## Layout

```
docs/
├── config.toml           base_url, theme, search, link checker, [extra] mode, github and product_version
├── Makefile              the docs/* targets (see Commands)
├── themes/tanuki/        the Tanuki theme, vendored unmodified (see The theme)
├── templates/            base.html and partials/sidebar.html (shadow Tanuki's), page.html, landing.html,
│                         internal/alias.html (the redirect page, see Redirects);
│                         Tera components: macros.html (the templates'),
│                         shortcodes/{ref,deep,callout,takeaways,diagram,vocabulary}.html (content's)
├── sass/site.scss        additions to Tanuki's styles
├── content/              the pages (see Content)
├── diagrams/             model.puml, style.puml and one <view>.puml per diagram
├── static/diagrams/      the rendered SVGs, committed
├── vocabulary/           gitlab.yaml, github.yaml: credential-free configurations for `sauron vocabulary`
├── data/vocabulary/      the four vocabulary documents the Language reference is built from, generated (see Vocabulary)
└── scripts/              check.py (the checker) and check_test.py
```

Generated and git-ignored: `public/` (the built site), `data/vocabulary/` (the vocabulary documents) and `scripts/__pycache__/` (the bytecode Python writes for the checker's tests).

## Commands

Run them from the repo root (see the root README's [Commands](../README.md#commands)).

```sh
make docs/build        # the vocabulary documents, then the site into docs/public/, drafts left out
make docs/serve        # the vocabulary documents, then the site on a local server with the drafts, rebuilt on each change
make docs/check        # the vocabulary documents, then check_test.py, check.py --complete and zola check
make docs/diagrams     # every view in diagrams/ to static/diagrams/<view>.svg (needs Docker)
make docs/vocabulary   # builds the CLI, then the four vocabulary documents
```

`build`, `serve` and `check` run `vocabulary` first, because the Language reference loads the vocabulary documents and Zola fails without them; so the three need Go as well, to build the CLI. They refuse any Zola but the pinned one. `ZOLA` names the binary when the pinned one is not `zola` on the `PATH`: `make docs/build ZOLA=/path/to/zola-0.23.6`.

`python3 docs/scripts/check.py` runs rules R1 to R18 and takes `--only R5,R6` (those rules only), `--list-ids` (every defined ID, one per line: records, criteria, features and elements) and `--complete` (adds R4: every functional requirement is linked from a feature, every non-functional requirement from a feature, control or ADR). `make docs/check` passes `--complete`, so a requirement nothing delivers fails it. R4 runs only with `--complete`, so its rules are named as `--complete --only R4,R7`. R18 reads files outside `content/`: every link to `base_url` in the READMEs, the CONSTITUTION files and `AGENTS.md` (this file and `docs/CONSTITUTION.md` included) must name a page of `content/`, and its fragment an explicit heading id, a record or criterion anchor or an element ID of that page. The checker's tests run alone from `docs/`: `python3 -m unittest scripts/check_test.py`.

## Pinned versions

| Tool | Pin | Used by |
|---|---|---|
| Zola | `0.23.6` (`ZOLA_VERSION` in `docs/Makefile`, and `zola@…` in the `check` and `build` jobs of `.github/workflows/docs.yaml`) | `build`, `serve`, `check` |
| Tanuki theme | `raskell-io/tanuki` at `ef090fa62d255fb0c12d407a84ebecc85d7a2793` (MIT, `min_version = "0.23.0"`), in `themes/tanuki/` | every page |
| PlantUML | `plantuml/plantuml:1.2026.10@sha256:2cf2f097652701319e29b9e6a809e68d4ddb06fbeeb696705c097da8fa6d0507` (`PLANTUML_IMAGE` in `docs/Makefile`) | `diagrams`: one image renders the same bytes on every machine |
| C4-PlantUML | `2.14.0`, the standard library bundled in that image (each view's `!include <C4/…>`) | every view |
| Python | 3.11 or later, standard library only (`tomllib`) | `check` |
| Go | the version `cli/go.mod` names (in CI, `go-version-file: cli/go.mod` in the `check` and `build` jobs) | `vocabulary`, and so `build`, `serve` and `check` |

The actions in `.github/workflows/docs.yaml` are pinned by SHA there.

## The theme

`themes/tanuki/` holds five paths of Tanuki at the pinned commit, unmodified: `LICENSE`, `theme.toml`, `templates/`, `sass/` and `static/`. Nothing else of that repository is copied. `config.toml` sets `mode = "docs"`.

| File in `templates/` | What it does |
|---|---|
| `base.html` | Tanuki's `base.html` at the pinned commit without its two JSON-LD blocks, which name another site as the publisher of every page |
| `partials/sidebar.html` | Shadows Tanuki's partial with the navigation below, keeping its markup and class names so Tanuki's `navigation.js` still works |
| `page.html` | Extends Tanuki's `page.html`: `block head` links `site.css`; `block content` prints the title, chips, lead, related box and body, then the Acceptance of a feature that lists criteria, a view's element table, or the table a page's `listing` names. On a record page the body is split into its records: each record's heading, chips (its ID and, but for a requirement, its status), lead, related box, the rest of its section and, for a requirement, its acceptance criteria |
| `landing.html` | The landing page (`content/_index.md`): title, lead and body |
| `internal/alias.html` | Replaces Zola's redirect page, written at every old URL a page lists in `aliases` (see [Redirects](#redirects)) |

`base.html` and `partials/sidebar.html` are derived from Tanuki's files of the same name at the pinned commit; an upgrade of the theme re-derives both from the new commit. Kept as Tanuki ships them: the on-page table of contents, prev/next within a section, search (`search_index.en.js`, elasticlunr), the light and dark themes and their toggle, and the Geist fonts served from the site.

**Navigation.** The sidebar lists the root pages as links, then each section as a heading that is not a link, with its pages and its subsections as collapsible groups, open when the current page's path starts with theirs. A group holds its pages and its own subsections, nested one level more: three levels at most (Architecture > Containers > Sauron CLI). A nested group's heading is not a link, except where a page has the group's path: then the heading opens that page, and the page is not listed again (Containers > Sauron CLI opens the Sauron CLI page, its workflows and Design decisions beneath it). A top-level section whose one published page is its own is drawn as one link, titled with the section's title: Decisions, which opens `decisions/system.md`. A record has no entry: it is a section of its page, and the page's on-page table of contents lists it by its title. A section or subsection with no published page at any depth is left out. Pages are in `weight` order; every section sorts its pages by weight (`sort_by = "weight"`), so prev/next follows weight, within one section: a container page leads to its sibling containers, and its `## Workflows` list leads down.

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

**A section that shares its path with a page.** `architecture/containers/sauron-cli/_index.md` and `sauron-plugin/_index.md` sit beside the pages `sauron-cli.md` and `sauron-plugin.md` and hold their workflow pages; the Sauron CLI's also holds its Design decisions page. They have the same five keys, `redirect_to` their own path (`architecture/containers/sauron-cli/`), and render nothing: Zola writes the container page at that URL and the workflow pages beneath it, and the sidebar draws the container page as the group's heading. Only these two sections share a path with a page.

### Redirects

A page that replaces older pages lists their URL paths in `aliases`, a top-level key: each a string with no leading `/` and a final `/` (`"requirements/functional/req-f-001/"`). Zola writes `templates/internal/alias.html` at each of them. That page goes to the new page and keeps the old URL's fragment; with no fragment, an old URL whose last segment is a record's ID (`decisions/adr-0006/`) lands on that record (`#adr-0006`). Without JavaScript it lands on the top of the page. The build refuses an alias two pages claim; an alias equal to a page's own path is lost without an error, so `check.py` (R1) refuses both.

## Content

The release-1 layout: 52 files, 12 of them `_index.md`. A file exists once its page is written.

```
content/
├── _index.md            the landing page
├── story.md             the problem, what Sauron does, one run end to end
├── concepts.md          Concepts and glossary: one diagram, the concepts and the glossary
├── who-this-is-for.md   per audience, what they find and where to start
├── requirements/        catalogue.md (every requirement in one table), then the record pages: functional.md,
│                        quality-attributes.md, constraints.md
├── features/            feat-01.md to feat-05.md
├── architecture/        context.md (System context, C1);
│                        containers/ overview.md (C2, with a section for each of the vocabulary page, the report
│                        directory and the container runtime), then sauron-cli.md and sauron-plugin.md;
│                        containers/sauron-cli/ (its workflows, C3): running-a-book.md, executing-a-step.md,
│                        hosting-plugins.md, drain-and-cancel.md; then design-decisions.md (a record page: the
│                        decisions that shape how the CLI works inside);
│                        containers/sauron-plugin/ (its workflow, C3): serving-a-plugin-call.md
├── decisions/           system.md (a record page, titled Decisions: the decisions that shape the system)
├── security/            threat-model.md (assumptions and scope, the trust boundaries, every threat in one table),
│                        threats.md and controls.md (record pages), known-gaps.md, reporting.md
├── use/                 for operators: getting-started.md, writing-scenarios.md, language-reference.md (generated
│                        from the vocabulary documents, see Vocabulary), configuration.md, commands.md,
│                        report-and-telemetry.md
├── extend/              for plugin authors: building-a-plugin.md, plugin-contract.md
└── project/             status.md, contributing.md (which file holds a fact and which CONSTITUTION a rule),
                         ci-pipeline.md, roadmap.md (the planned work the user names)
```

**A record is a section of a record page.** A requirement, an ADR, a threat and a control are records; a page of kind `requirement`, `adr`, `threat` or `control` holds one or more of them, in ID order. A record's title is written once, as its heading, and its anchor is its ID in lower case: `## Run a feature file or a book {#req-f-008}`, so `ADR-0011` is `decisions/system.md#adr-0011`. A feature is one page. An element and an acceptance criterion have no section of their own: the page that defines them is in the File column, and the anchor is their ID as written (`#REQ-F-008.2`, `#ctr.report`).

| ID | Scheme | File |
|---|---|---|
| Functional requirement | `REQ-F-NNN` | a record of `requirements/functional.md` |
| Non-functional requirement, quality attribute | `NFR-<q>-NNN`, `<q>` one of `SEC` `OBS` `REL` `PRF` `MNT` | a record of `requirements/quality-attributes.md` |
| Non-functional requirement, constraint | `NFR-<q>-NNN`, `<q>` one of `PRT` `SUP` | a record of `requirements/constraints.md` |
| Acceptance criterion | `<requirement ID>.<n>`, `n` from 1 (`REQ-F-008.2`) | `[[extra.records.criteria]]` of its requirement's record |
| Feature | `FEAT-NN` | `features/feat-NN.md` |
| ADR | `ADR-NNNN` | a record of `decisions/system.md` when it shapes the system, of its container's `architecture/containers/<container>/design-decisions.md` when it shapes how that container works inside (today the Sauron CLI's only); the rule is in [CONSTITUTION.md](CONSTITUTION.md#adr-or-not). An ID is on one page and never changes with the page |
| Threat | `THR-NNN` | a record of `security/threats.md` |
| Control | `CTL-NNN` | a record of `security/controls.md` |
| Element | `ctx.<name>`, `ctr.<name>`, `cmp.<view>.<name>` with `<view>` one of `run` `int` `host` `sdk`; characters `[a-z0-9.]`, so a multi-word name is joined without a separator (`ctx.pluginauthor`, alias `ctx_pluginauthor`) | the view at its level: `ctx.` in `architecture/context.md`, `ctr.` in `architecture/containers/overview.md`, `cmp.run.` `cmp.int.` `cmp.host.` in `architecture/containers/sauron-cli/{running-a-book,executing-a-step,hosting-plugins}.md`, `cmp.sdk.` in `architecture/containers/sauron-plugin/serving-a-plugin-call.md` |

### User-facing facts

A user-facing fact lives on one page of the site and in no README (the root [CONSTITUTION](../CONSTITUTION.md#one-file-per-fact-or-rule)); a README or CONSTITUTION links the page by its address under `base_url`. A change to one of these facts updates its page:

| Fact | Page | File |
|---|---|---|
| The glossary | [Concepts and glossary](https://delfimarime.github.io/sauron/concepts/#glossary) | `content/concepts.md` |
| What `run` binds today | [Status](https://delfimarime.github.io/sauron/project/status/#status) | `content/project/status.md` |
| Commands and flags, with signals | [Commands reference](https://delfimarime.github.io/sauron/use/commands/#commands-and-flags) | `content/use/commands.md` |
| The `vocabulary` command | [Commands reference](https://delfimarime.github.io/sauron/use/commands/#the-vocabulary) | `content/use/commands.md` |
| Units of test | [Writing scenarios](https://delfimarime.github.io/sauron/use/writing-scenarios/#units-of-test) | `content/use/writing-scenarios.md` |
| The language, with custom placeholders | [Writing scenarios](https://delfimarime.github.io/sauron/use/writing-scenarios/#the-language) | `content/use/writing-scenarios.md` |
| The sentences, placeholder types and dynamic values; the vocabulary document | [Language reference](https://delfimarime.github.io/sauron/use/language-reference/#the-vocabulary-document) | `content/use/language-reference.md` |
| Configuration | [Configuration reference](https://delfimarime.github.io/sauron/use/configuration/#configuration) | `content/use/configuration.md` |
| The report directory | [Report and telemetry](https://delfimarime.github.io/sauron/use/report-and-telemetry/#report-directory) | `content/use/report-and-telemetry.md` |
| Telemetry | [Report and telemetry](https://delfimarime.github.io/sauron/use/report-and-telemetry/#telemetry) | `content/use/report-and-telemetry.md` |
| What the SDK's packages offer a plugin author, a minimal plugin, describing a sentence, quoting | [Building a plugin](https://delfimarime.github.io/sauron/extend/building-a-plugin/#packages) | `content/extend/building-a-plugin.md` |
| The plugin contract: settings schema, protocol, versioning and releases | [The plugin contract](https://delfimarime.github.io/sauron/extend/plugin-contract/#settings-schema) | `content/extend/plugin-contract.md` |

A section that moved from a README keeps its README anchor as an explicit heading id on its page (`## Configuration {#configuration}`), which is what the links above name.

## Front matter

Every page has `title` (on one line), `description` (the lead, rendered large, 20 to 240 characters), `weight`, optionally `aliases` (see [Redirects](#redirects)) and `draft = true` at the top level, and:

```toml
[extra]
kind     = "narrative"   # narrative | requirement | feature | view | adr | threat | control
audience = ["operator"]  # 1+ of: non-technical product-manager product-owner operator developer plugin-author security
level    = "detail"      # overview | detail | reference
```

A page of kind `requirement`, `adr`, `threat` or `control` is a record page: its `[extra]` holds `kind`, `audience`, `level` and 1+ `[[extra.records]]` tables, and the keys of the kind are keys of each record. No page has `[taxonomies]`: a link is a key of a record, or of `[extra]` on a feature.

| Kind | `[extra]` adds | The links written here |
|---|---|---|
| narrative | `listing`, the table generated under the body: `requirements` on `requirements/catalogue.md`, `threats` on `security/threat-model.md` | none |
| feature | `id`; `slug` at the top level gives the URL; optionally `acceptance`, the IDs of the criteria it is accepted by, each a criterion of a requirement it lists | `requirements` (1+), `elements` (1+) |
| view | `view` (c1, c2, c3, sequence, state, dfd), `diagram`; on a view that defines elements (System context, Containers > Overview, the four workflow pages with a C3 view), `[[extra.elements]]` tables with `id`, `name`, `type`, `role`, and optionally `details` (inline Markdown, the technology first), `source` (a repository path, as `rules` below) and `page` (the content path of the page that covers the element, optionally with the `#<anchor>` of a section of it: `architecture/containers/overview.md#report-directory`, `use/configuration.md#configuration`) | none |

| Kind | Each `[[extra.records]]` table has | The links written in the record |
|---|---|---|
| requirement | `id`, `area`, `priority` (must, should, could, unset), then 1+ `[[extra.records.criteria]]` tables (below); no `status` | none |
| adr | `id`, `status` (proposed, accepted, deprecated, superseded), `date`, `dated_by` (commit, writing), `supersedes`, `rules` | `requirements`, `elements` (1+; on a container's Design decisions page, 1+ of them a component of that container) |
| threat | `id`, `boundary` (TB-1 to TB-5), `stride` (S, T, R, I, D, E), `status` (mitigated, partially-mitigated, accepted-gap); `likelihood` and `impact` (low, medium, high) only when the user rates the threat | `elements` (1+) |
| control | `id`, `status` (implemented, partial) | `threats` (1+), `requirements`, `elements` (1+: the components that implement it) |

A record page, with one record of a requirement. The record's lead is its EARS statement, and its acceptance criteria are data:

````toml
+++
title = "Functional requirements"
description = "The functional requirements: what Sauron does for you, each stated as one sentence with its acceptance criteria."
weight = 2
aliases = ["requirements/functional/req-f-008/"]   # the URLs of the pages this one replaces

[extra]
kind = "requirement"                       # every record of the page is of this kind
audience = ["product-owner", "operator", "developer", "plugin-author"]
level = "detail"

[[extra.records]]
id = "REQ-F-008"                           # first key
area = "run"
priority = "must"

[[extra.records.criteria]]                 # under their record
id = "REQ-F-008.1"                         # first key: the requirement's ID and a number, increasing
given = "a feature file whose scenario passes"
when = "`sauron run` ends"
then = "it exits zero"                     # one observable outcome; inline Markdown; no final period
+++

How to read the page: one paragraph of 20 words or more, before the first record.

## Run a feature file or a book {#req-f-008}

When `sauron run <path> <report-dir>` is given a feature file or a book, the CLI shall … (the lead)

The rest of the record's section.
````

- **The body of a record page** opens with a paragraph of 20 words or more; then every `##` heading is a record, `## <title> {#<id in lower case>}`, in the order of `[[extra.records]]`, which is ID order (by scheme, then by number), and nothing follows the last record. The first block under a heading is one paragraph of 20 to 240 characters, the record's lead; a record's section has 20 words or more. An ADR's section then has `### Context`, `### Decision`, `### Alternatives considered` and `### Consequences`, each with text; a threat's and a control's headings are in [CONSTITUTION.md](CONSTITUTION.md#threats). No record is a draft.
- **`page.html` splits a record page's HTML at each `<h2 id="`**: chunk *n* is record *n*, and a chunk whose id is not that record's ID in lower case fails the build. `config.toml` therefore leaves `insert_anchor_links` unset.
- A criterion has exactly these four keys, each a non-empty string, and reads "Given {given}, when {when}, then {then}." The templates render a requirement's criteria at the end of its record, one block per criterion anchored at its ID, with its ID as a chip. On a feature with `acceptance`, `page.html` renders `## Acceptance` (`id="acceptance"`): each listed criterion's sentence, linked to it.
- `rules` and an element's `source` hold repository-relative paths to a `.md` or `.proto` file, optionally with an anchor (`cli/CONSTITUTION.md#language-and-binding`); the templates render them as `<github>/blob/main/<path>`, `<github>` being `[extra] github` in `config.toml`. Where a repository link may stand, and what it may target, is in [CONSTITUTION.md](CONSTITUTION.md#no-pointers-to-code).
- The root `_index.md` sets `template = "landing.html"`. A section `_index.md` below the root has the keys of [The theme](#the-theme) only.
- `config.toml` defines no taxonomy. The templates generate the other side of each written link by scanning the five feature pages and the records of the two ADR pages, `security/threats.md` and `security/controls.md` (the `linkers` component of `macros.html`): "Delivered by", "Decided in" and "Controls" in the related box of the target record, "Superseded by" on a replaced ADR, and "Linked from:", the last line of an element's Details cell in a view's element table. Each generated link is the record's title, to its anchor on its page.
- The catalogue lists the records of the three requirement pages under one group row per page. Its "Delivered by" cell lists the features that list the requirement. For a requirement no feature lists, it shows what R4 accepts for it, under the label the requirement's own record uses: `Controls:` and its controls, else `Decided in:` and its ADRs. No cell is empty.
- The trust boundaries: TB-1 the operator's host and inputs into the `sauron` process; TB-2 `sauron` and a plugin process; TB-3 `sauron` and the Git hosts and engines; TB-4 `sauron` and downloaded content; TB-5 `sauron` and its outputs. A threat's `boundary` renders as a link, in its related box and in the Boundary column of the threat table, to that boundary's heading on `security/threat-model.md`: the five headings there carry the ids `{#tb-1}` to `{#tb-5}`, the boundary's ID in lower case.
- `product_version` in `config.toml` is shown in every footer and must equal `version` in [cli/package.json](../cli/package.json), because Zola cannot read a file outside the site; `check.py` (R10) fails when they differ.

## Components in content

Zola 0.23 has no shortcodes: a page calls the Tera components of `templates/shortcodes/`.

| Call | Renders |
|---|---|
| `{{ <ref id="ADR-0011" /> }}` | A name, linked: a record's title, to its anchor on its page (`#adr-0011`); a feature's title, to its page; for a criterion (`REQ-F-008.2`), "<requirement title>, criterion <n>" linked to `#<id>` on its requirement's page; an element's name, to its `page` when it has one, else to its defining view at `#<id>`. The ID is not printed; an unknown ID, or a criterion its requirement does not define, fails the build. A content component cannot load a page, so `ref` reads the file that holds the ID as plain text: a record's name is its heading line, the one that ends with `{#<id in lower case>}` |
| `{% <deep title="For engineers"> %}…{% </deep> %}` | A collapsed block |
| `{% <callout kind="note"> %}…{% </callout> %}` | An aside; `kind` is one of `note`, `warning`, `security`; another fails the build |
| `{% <takeaways> %}…{% </takeaways> %}` | At most three bullets; a fourth fails the build. Narrative and feature pages only, never a view |
| `{{ <diagram src="c1-context" alt="…" /> }}` | `static/diagrams/<src>.svg` inlined, with an "Open full size" link |
| `{{ <vocabulary part="common" /> }}` | One part of the Language reference, from the four vocabulary documents (see [Vocabulary](#vocabulary)); `part` is one of `common`, `gitlab`, `github`, `ci`, `argo`, `types`, `values`. Only `use/language-reference.md` calls it |

## Adding a page or a record

A page: copy the exemplar of its kind. A record: add its `[[extra.records]]` table and its `## <title> {#<id in lower case>}` section to its page, both at its place in ID order, with the next free ID of its scheme. Then run `make docs/check`.

| Kind | Exemplar | Then |
|---|---|---|
| requirement (a record) | the first record of `requirements/functional.md`, `requirements/quality-attributes.md` or `requirements/constraints.md` | Add an `NFR` to the page of its set (its `<q>`); write the statement as the lead and 1+ `[[extra.records.criteria]]`, numbered from 1; write no Acceptance section and no link list. Link a `REQ-F` from a feature and an `NFR` from a feature, control or ADR, never from itself |
| feature | `features/feat-01.md` | Set `slug`; list the requirements it satisfies and the elements that realise it, and in `acceptance` the criteria it is accepted by |
| view | `architecture/context.md` | Add the `.puml` view and render it (see Diagrams); define the elements at that level in `[[extra.elements]]`, or, when it only reuses elements defined elsewhere (`architecture/containers/sauron-cli.md`), write the Elements table in Markdown with the same four columns and each element by `ref` |
| workflow page | `architecture/containers/sauron-cli/running-a-book.md` | Put it in its container's section (`containers/<container>/`); kind `view`, `view = "c3"` and its C3 view as `diagram`, its sequence under `## The sequence`, its components in `[[extra.elements]]` (the shape is in [CONSTITUTION.md](CONSTITUTION.md#views)); end its body with `## Decisions this workflow follows {#decisions}`, one list item per decision its sequence follows, by `ref`; add a line for it to the container page's `## Workflows`. A container's first workflow page also needs the section `_index.md` of [The theme](#the-theme) |
| adr (a record) | the first record of `decisions/system.md` | Choose its page by [CONSTITUTION.md](CONSTITUTION.md#adr-or-not). Date it from the introducing commit (`git log --reverse --date=short --format='%ad' -S'<symbol>' -- <path> \| head -1`, `dated_by = "commit"`), otherwise the writing date (`dated_by = "writing"`); write it once the user has given its alternatives. A container's first such record also needs the page: `architecture/containers/<container>/design-decisions.md`, kind `adr`, and its path added to the three lists of ADR pages in `templates/macros.html` (in `home`, and in `linkers` for the kinds `adr` and `any`) |
| threat (a record) | the first record of `security/threats.md` | Name the boundary and the elements; with no control, `status = "accepted-gap"` and a line on `security/known-gaps.md` |
| control (a record) | the first record of `security/controls.md` | List the threats it mitigates (1+) and the components that implement it in `elements` (1+) |
| narrative | `story.md` | Kind `narrative`; a takeaways block unless the level is `reference` |

A new section needs its `_index.md` in the form of [The theme](#the-theme). A page that replaces another lists the old URL in `aliases`. A new ID scheme also needs a branch in the `home` component of `templates/macros.html`, which maps an ID to the file that holds it, and its entries in `SCHEMES` and `RECORD_PAGES` of `scripts/check.py` (an element prefix: `ELEMENT_ID` and `ELEMENT_FILES`, the page that defines it; a link key: `LINK_KEYS` and `LINK_PREFIX`).

## Diagrams

`diagrams/model.puml` defines every C4 element once, as one procedure per element (`!procedure $ctr_cli()` wrapping `Container(ctr_cli, …)`); the alias is the element ID with dots as underscores. The model is by role: an element is what a system or container does for Sauron, and the products that play the role are its technology label (the Git Repository Server is GitHub or GitLab). `style.puml` holds the shared skinparams, the trust boundary's tag and the fills of the foreign elements (`external_system`, `external_container`), darker than C4-PlantUML's so that their white text has a contrast of 4.5 to 1 or more. A C4 view includes both, calls the elements it shows, writes its own `Rel` lines and draws its legend inside the diagram (`SHOW_LEGEND()`); a sequence view draws none. Two views are plain PlantUML and include neither, because what they draw is no element of the architecture: `concepts` (the concepts) and `state-drain` (a state diagram of a run's states).

| View | Shows | Page |
|---|---|---|
| `c1-context` | Sauron and the people and systems around it | Architecture > System context |
| `c2-containers` | Sauron and the foreign systems it touches, opened into containers, each in its system's boundary | Containers > Overview |
| `c2-sauron-cli`, `c2-sauron-plugin` | one container Sauron owns and what it relates to | the container's page under Containers |
| `c2-vocabulary-page`, `c2-report-directory`, `c2-container-runtime` | one container Sauron owns and what it relates to | the container's section of Containers > Overview |
| `c3-cli-run-pipeline`, `seq-run` | the components of a run and a run end to end | Sauron CLI > Running a book |
| `c3-cli-integration`, `seq-step` | the components of a step and one step | Sauron CLI > Executing a step |
| `c3-plugin-host`, `seq-plugin-start` | the components that host plugins; launch, settings, configure and close | Sauron CLI > Hosting plugins |
| `state-drain` | drain and cancel | Sauron CLI > Drain and cancel |
| `c3-plugin-sdk`, `seq-plugin-call` | the components of the SDK; one operation, from the matching step to the applied response | Sauron plugin > Serving a plugin call |
| `sec-trust-boundaries` | the five trust boundaries and what crosses each | Security > Threat model |
| `concepts` | the concepts the other pages use | Concepts and glossary |

`make docs/diagrams` renders every `.puml` except `model.puml` and `style.puml` with `-tsvg -nometadata` into `static/diagrams/`, and the SVGs are committed beside their sources. A page shows a view with the `diagram` component.

## Vocabulary

`make docs/vocabulary` builds `cli/bin/sauron`, then runs `sauron vocabulary --format yaml` for each configuration in `vocabulary/` (`gitlab`, `github`) and each engine (`ci`, `argo`), into `data/vocabulary/<repository>-<engine>.yaml`: four vocabulary documents. The configurations hold no token and no plugin; what the command does is on the site's [Commands reference](https://delfimarime.github.io/sauron/use/commands/#the-vocabulary), and the document's format on its [Language reference](https://delfimarime.github.io/sauron/use/language-reference/#the-vocabulary-document). Nothing generated is committed, because the documents carry the commit hash.

Zola builds `content/use/language-reference.md` from the four documents: under each of its headings the page calls the `vocabulary` component (`templates/shortcodes/vocabulary.html`), which loads them with `load_data`, so `zola build` and `zola check` fail without them. A sentence is keyed by its keyword and text, and its part is the documents that hold it:

| `part` | Prints |
|---|---|
| `common` | the sentences in all four documents, grouped under Given, When, Then |
| `gitlab`, `github` | the sentences in both documents of that Git host and in none of the other |
| `ci`, `argo` | the sentences in both documents of that engine and in none of the other; `argo`, the last part, also prints a sentence held in any other combination, naming its documents, so none is dropped |
| `types`, `values` | one table each, of the placeholder types and of the dynamic values; a type or value not in all four names its documents |

Every value the component prints is escaped (the descriptions hold `{{ … }}` and `<alias>`). The site hosts no page that `sauron vocabulary --format html` writes: the four old addresses (`vocabulary/<repository>-<engine>/`) redirect to the Language reference.

## Workflow

1. Change pages, templates or views; render the diagrams after a `.puml` change and commit the SVGs with it.
2. `make docs/serve` to read the result, drafts included; `make docs/check` before committing.
3. CI: when `ci.yaml` calls `docs.yaml` is in the root README's [CI](../README.md#ci). Its jobs: `check` (sets up Zola and Go, then `make docs/check`, which generates the vocabulary documents first), `diagrams` (`make docs/diagrams`, then `git status --porcelain docs/static/diagrams` must print nothing, so a stale or uncommitted SVG fails; an SVG with no `.puml` fails R9 of `check`), `build` (sets up Go and Zola, then `make docs/vocabulary docs/build`, uploaded as the Pages artifact) and, on `main` only, `deploy` to the `github-pages` environment, one deployment at a time (concurrency group `pages`). The deploy fails until GitHub Pages is enabled in the repository settings with GitHub Actions as its source, which is the repository owner's step.
