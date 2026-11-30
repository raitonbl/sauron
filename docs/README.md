# Sauron documentation site

`docs/` is a [Zola](https://www.getzola.org/) website and release 1 of Sauron's documentation: what Sauron is, what it must do, what it offers, how it is built and why, how it is secured, and how to use and extend it, for seven audiences. Its address is <https://raitonbl.github.io/sauron>, where the `deploy` job publishes it from `main` once GitHub Pages is enabled in the repository settings (source: GitHub Actions); until then that address serves nothing. The rules every page follows are in [CONSTITUTION.md](CONSTITUTION.md); the vocabulary the pages use is the glossary of the site's own page [Concepts](https://raitonbl.github.io/sauron/introduction/concepts/#glossary) (`content/introduction/concepts.md`). The site is also the one home of the user-facing facts: [User-facing facts](#user-facing-facts) names the page that holds each.

## Layout

```
docs/
├── config.toml           base_url, theme, search, link checker, [extra] github, and under [extra.devlab] the footer,
│                         the navigation and the collections (see The theme)
├── Makefile              the docs/* targets (see Commands)
├── themes/devlab-theme/  the DevLab theme, vendored unmodified (see The theme)
├── templates/            base.html (extends DevLab's), doc-page.html and docs.html (derived from DevLab's),
│                         partials/site/body.html, partials/page-heading-extra.html,
│                         internal/alias.html (the redirect page, see Redirects);
│                         Tera components: macros.html (the templates'),
│                         shortcodes/{ref,diagram,vocabulary}.html (content's)
├── sass/site.scss        the web app's tokens mapped onto DevLab's properties, the fonts, then the styles of the site's own templates and components
├── content/              the pages (see Content)
├── diagrams/             model.puml, style.puml and one <view>.puml per diagram
├── adr/                  unpublished engineering records, indexed by the root DECISIONS.md; Zola never reads them
├── static/diagrams/      the rendered SVGs, committed
├── static/fonts/         the seven latin faces and their licences; static/logo.png, static/favicon.png: the mark and the favicon
├── static/api/           the CLI's JSON Schemas, copied from cli/api/ so each is served at its $id, generated (see Commands)
├── vocabulary/           gitlab.yaml, github.yaml: credential-free configurations for `sauron export vocabulary`
├── data/vocabulary/      the four vocabulary documents the Language reference is built from, generated (see Vocabulary)
└── scripts/              check.py (the checker) and check_test.py
```

Generated and git-ignored: `public/` (the built site), `data/vocabulary/` (the vocabulary documents), `static/api/` (the CLI's schemas) and `scripts/__pycache__/` (the bytecode Python writes for the checker's tests).

## Commands

Run them from the repo root (see the root README's [Commands](../README.md#commands)).

```sh
make docs/build        # the vocabulary documents and the schemas, then the site into docs/public/, drafts left out
make docs/serve        # the vocabulary documents and the schemas, then the site on a local server with the drafts, rebuilt on each change
make docs/check        # the vocabulary documents and the schemas, then check_test.py, check.py --complete and zola check
make docs/diagrams     # every view in diagrams/ to static/diagrams/<view>.svg (needs Docker)
make docs/vocabulary   # builds the CLI with `make cli/compile` (no web app), then the four vocabulary documents
make docs/api          # clears static/api/, then copies cli/api/ into it as it is
```

`build`, `serve` and `check` run `vocabulary` first, because the Language reference loads the vocabulary documents and Zola fails without them; so the three need Go as well, to build the CLI. They run `api` too: Zola copies `static/` to the site's root, so each schema under `cli/api/` is served at its `$id`, and the Language reference links it. They refuse any Zola but the pinned one. `ZOLA` names the binary when the pinned one is not `zola` on the `PATH`: `make docs/build ZOLA=/path/to/zola-0.23.6`.

`python3 docs/scripts/check.py` runs rules R1 to R19 and takes `--only R5,R6` (those rules only), `--list-ids` (every defined ID, one per line: records, criteria, features and elements) and `--complete` (adds R4: every functional requirement is linked from a feature, every non-functional requirement from a feature, control or ADR). `make docs/check` passes `--complete`, so a requirement nothing delivers fails it. R4 runs only with `--complete`, so its rules are named as `--complete --only R4,R7`. R18 reads files outside `content/`: every link to `base_url` in the READMEs, the CONSTITUTION files, `AGENTS.md`, `ARCHITECTURE.md` and `DECISIONS.md` (this file and `docs/CONSTITUTION.md` included) must name a page or a section of `content/`, and its fragment an explicit heading id, a record or criterion anchor or an element ID of that page. R19 reads `webapp/src/styles/tokens.css`, and each custom property of the `app-dark`, `app-light` and `app-base` mixins of `sass/site.scss` must have that block's value. The checker's tests run alone from `docs/`: `python3 -m unittest scripts/check_test.py`.

## Pinned versions

| Tool | Pin | Used by |
|---|---|---|
| Zola | `0.23.6` (`ZOLA_VERSION` in `docs/Makefile`, and `zola@…` in the `check` and `build` jobs of `.github/workflows/docs.yaml`) | `build`, `serve`, `check` |
| DevLab theme | `1.3`, the tag `v1.3` of `codeberg.org/RiPetitor/devlab-theme` (tag commit `6d2da15b83f4598d79f1dceb51e55a3f9a54ebd3`; MIT, `min_version = "0.23.6"`), in `themes/devlab-theme/`, held by the digest in [The theme](#the-theme) | every page |
| PlantUML | `plantuml/plantuml:1.2026.10@sha256:2cf2f097652701319e29b9e6a809e68d4ddb06fbeeb696705c097da8fa6d0507` (`PLANTUML_IMAGE` in `docs/Makefile`, and the `diagrams` job's container in `.github/workflows/docs.yaml`: bump both) | `diagrams`: one image renders the same bytes on every machine |
| C4-PlantUML | `2.14.0`, the standard library bundled in that image (each view's `!include <C4/…>`) | every view |
| Python | 3.11 or later, standard library only (`tomllib`) | `check` |
| Go | the version `cli/go.mod` names (in CI, the `golang:1.27-trixie` container, pinned by digest, of the `check` and `build` jobs: bump it with `cli/go.mod`) | `vocabulary`, and so `build`, `serve` and `check` |
| Fonts | `@fontsource/inter`, `space-grotesk` and `jetbrains-mono` `5.3.0` (the web app's pins in `webapp/package.json`), latin woff2 only, copied into `static/fonts/` with their OFL licences | every page |

The actions in `.github/workflows/docs.yaml` are pinned by SHA there, and its container images by digest.

## The theme

`themes/devlab-theme/` holds six paths of DevLab's `v1.3` archive, unmodified: `LICENSE`, `THIRD_PARTY_NOTICES.md` (the licences of what the theme bundles), `theme.toml`, `templates/`, `sass/` and `static/`, 240 files. Nothing else of the archive is copied. The directory keeps that name, because DevLab's templates name each other by it (`devlab-theme/templates/…`). The copy is held by its digest:

```sh
(cd docs/themes/devlab-theme && find LICENSE THIRD_PARTY_NOTICES.md theme.toml templates sass static -type f | LC_ALL=C sort | xargs shasum -a 256 | shasum -a 256)
# e1d121ba9a769fae8a23ad347f48f735e5df2c9fc3126806c6ca9f5b871b3b37
```

An upgrade removes the directory, copies the six paths whole from the newer tag's archive, re-derives `doc-page.html` and `docs.html` (below), runs `make docs/check docs/build`, and writes the new version, tag, commit and digest here. It also checks that every DevLab property `site.scss` sets still exists in the new tag's `sass/`.

`config.toml` sets `theme = "devlab-theme"`, the two code colour themes (`light_theme` and `dark_theme` under `[markdown.highlighting]`: DevLab colours code inline), the footer (`[extra.devlab.footer]`: its `note`, and a link to the repository), the brand (`[extra.devlab.brand]`: the mark `logo.png`, the wordmark "sauron") and the navigation and collections below. Every other option of DevLab keeps the default of its `theme.toml`.

`templates/` holds ten files:

| File in `templates/` | What it does |
|---|---|
| `base.html` | Extends DevLab's `base.html`; its two blocks are `head_extra` (the PNG favicon) and `extra_styles` (links `site.css` after the theme's styles) |
| `doc-page.html` | The layout of a page. DevLab's file of the same name with one line replaced: where DevLab prints `page.content`, it prints `partials/site/body.html` for the page, and sets `devlab_enhancement_content` to that body, so DevLab loads its table and copy scripts for a generated table too |
| `docs.html` | The layout of a section. DevLab's file of the same name with one region replaced (its two blocks that print `section.content`, and the cards between them): a section with a body prints `partials/site/body.html` for the section, in the same way; one without prints DevLab's cards (`partials/docs-overview.html`) |
| `partials/site/body.html` | The body of a page of the site: a record page's records (the `record_page` component), else its content; then a view's element table, or the table a page's `listing` names |
| `partials/page-heading-extra.html` | A slot DevLab includes under a page's description: the chips (level and audiences) of a page that has a `kind` |
| `macros.html` | The templates' components: the records, their chips, related boxes and criteria, the element table, the generated tables and links |
| `shortcodes/ref.html`, `shortcodes/diagram.html`, `shortcodes/vocabulary.html` | The site's content components (see [Components in content](#components-in-content)) |
| `internal/alias.html` | Replaces Zola's redirect page, written at every old URL a page lists in `aliases` (see [Redirects](#redirects)) |

`doc-page.html` and `docs.html` are derived from DevLab's files of the same name at the pinned tag and differ from them only by that line and that region; an upgrade of the theme re-derives both. The root page uses DevLab's `index.html`. Kept as DevLab ships them: the header, the sidebar, the on-page contents, the breadcrumbs and previous and next of a page, search (`search_index.en.js`, elasticlunr), the light, dark and system colour modes and their toggle (DevLab's behaviour, but not its colours, fonts or brand), the code blocks with their language label and copy button, and the footer.

**Colours and fonts.** Four points. (1) `site.scss` copies the app's tokens and maps them onto DevLab's properties under DevLab's three mode selectors, with a print block last. (2) Callout and badge text stays the text colour, and the state colours go on edges and borders. (3) The fonts are self-hosted, with relative URLs because `base_url` has a path. (4) `logo.png` and `favicon.png` are `sips -z` exports of `webapp/src/assets/logo.png`.

**Navigation.** A top-level directory of `content/` is a collection, and there are three: `introduction`, `use`, `architecture`. `config.toml` registers each and links it in the top bar, after Home:

```toml
[extra.devlab.navigation]
links = [
  { name = "Home", path = "/" },
  { collection = "introduction" },
  { collection = "use" },
  { collection = "architecture" },
]

[extra.devlab.collections.introduction]
section = "introduction/_index.md"
```

The top bar shows four links, Home and the three collections in that order (Home, Introduction, Use, Architecture), the current page's collection marked; a collection's link opens its cards page. Every page of a collection shows the collection's sidebar, headed by the collection's title: the section's pages in `weight` order, then its sub-sections in `weight` order. A sub-section with children is a group: its title opens the sub-section's own page and its children are nested beneath it, three levels at most (Architecture > Containers > Sauron CLI). A sub-section with no child is a plain link, after the pages: Decisions, the last entry of Architecture. The three sidebars:

| Collection | Its sidebar, in order | Links | Groups |
|---|---|---|---|
| Introduction | Overview, Concepts, Features, then the group Requirements (Functional requirements, Quality attributes, Constraints) | 7 | 1 |
| Use | Getting started, Writing scenarios, Language reference, Configuration reference, Commands reference, Report and telemetry, then the group Extend (Building a plugin, The plugin contract) | 9 | 1 |
| Architecture | System context, then the group Containers (Overview, and the groups Sauron CLI and Sauron plugin with their pages), the group Security (Threat model, Threats, Controls, Known gaps, Reporting a vulnerability), then Decisions | 18 | 4 |

A record has no entry: it is a section of its page, and the on-page contents lists it by its title, its `###` headings beneath it. A page shows breadcrumbs and previous and next within its collection, across its sub-sections (the breadcrumbs of a page of a sub-section have three levels: Use, Extend, the page); a section's page shows neither. The home page has no sidebar. `check.py` (R13) refuses a top-level directory that is not registered and linked once, and a registered collection with no directory.

**A section is one of two shapes.** Every section sorts by weight, and a `.md` file never shares its path with a section directory (`sauron-cli.md` beside `sauron-cli/`): the two would show twice in the sidebar.

A cards page has exactly these keys, a description of 20 to 240 characters, no body and no `[extra]`; DevLab draws its title, its description and one card per child (the child's title and description). It may also list `aliases`, the old addresses of a section that moved (see [Redirects](#redirects)). There are six: the three collection roots, `architecture/containers/_index.md` (Containers), `use/extend/_index.md` (Extend) and `architecture/security/_index.md` (Security):

```toml
+++
title = "Architecture"
description = "How Sauron is built: the systems around it, its containers and their workflows, its threat model and controls, and the decisions that shape it."
weight = 4
sort_by = "weight"
template = "docs.html"                   # without it a section renders no sidebar
page_template = "doc-page.html"          # on a collection root only: the layout of every page beneath it
+++
```

A page of the site has the same keys, optionally `aliases`, then `[extra]` and a body as any page of its kind (see [Front matter](#front-matter)); its URL is the section's. There are four: `introduction/requirements/_index.md` (Requirements, a narrative page that ends with the table of every requirement), `architecture/decisions/_index.md` (Decisions, a record page) and the two container pages, `architecture/containers/sauron-cli/_index.md` and `architecture/containers/sauron-plugin/_index.md` (views), which hold their workflow pages; the Sauron CLI's also holds its Design decisions page.

### Redirects

A page that replaces older pages lists their URL paths in `aliases`, a top-level key: each a string with no leading `/` and a final `/` (`"requirements/functional/req-f-001/"`). A page, a section of either shape and the root `_index.md` may have it: Decisions lists `decisions/system/` and the old addresses of its records, and the root lists the addresses of the four removed Project pages, which land on the home page. Extend and Security were collections of their own: each of their nine files lists its own old address beside the aliases it already had (`extend/` on `use/extend/_index.md`, `extend/plugin-contract/` on `use/extend/plugin-contract.md`, `security/` on `architecture/security/_index.md`, `security/threats/` on `architecture/security/threats.md`), so every old URL is one redirect to the page that now holds it, in one hop. Zola writes `templates/internal/alias.html` at each alias. That page goes to the new page, at the fragment the first of these rules gives:

1. An old URL of a page that is now a section of another page lands on that section, whatever its fragment:

   | Old path ends with | Lands on |
   |---|---|
   | `features/run-a-feature/` | `#feat-01` of `introduction/features/` |
   | `features/run-a-book/` | `#feat-02` |
   | `features/validate/` | `#feat-03` |
   | `features/vocabulary/` | `#feat-04` |
   | `features/extend-with-plugins/` | `#feat-05` |
   | `who-this-is-for/` | `#who-it-is-for` of `introduction/overview/` |

2. An old URL whose last segment is a record's ID (`decisions/adr-0006/`) lands on that record (`#adr-0006`), unless its fragment is one of the record's criteria, which is kept.
3. With no fragment, the old URL of a container folded into Containers > Overview (`architecture/containers/report-directory/`) lands on its section there (`#report-directory`).
4. Any other old URL keeps its fragment.

Without JavaScript an old URL lands on the top of the page. The build refuses an alias two pages claim; an alias equal to a page's own path is lost without an error, so `check.py` (R1) refuses both.

## Content

The release-1 layout: 38 files, 11 of them `_index.md`. A file exists once its page is written.

```
content/
├── _index.md            the landing page: one line and five cards
├── introduction/        _index.md (cards); overview.md (the problem, what Sauron does, one run end to end, and per
│                        audience where to start); concepts.md (Concepts: one diagram, the concepts and the glossary);
│                        features.md (a record page: the five features);
│                        requirements/ _index.md (Requirements: every requirement in one table), then the record
│                        pages: functional.md, quality-attributes.md, constraints.md
├── use/                 _index.md (cards); for operators: getting-started.md, writing-scenarios.md,
│                        language-reference.md (generated from the vocabulary documents, see Vocabulary),
│                        configuration.md, commands.md, report-and-telemetry.md;
│                        extend/ _index.md (cards); for plugin authors: building-a-plugin.md, plugin-contract.md
└── architecture/        _index.md (cards); context.md (System context, C1);
                         containers/ _index.md (cards), overview.md (C2: the table of the operator and the foreign
                         systems with the roles each provides, then a section for each of the web app, the
                         report directory and the container runtime);
                         containers/sauron-cli/ _index.md (the container page), its workflows (C3):
                         running-a-collection.md, executing-a-step.md, hosting-plugins.md, drain-and-cancel.md; then
                         design-decisions.md (a record page: the decisions that shape how the CLI works inside);
                         containers/sauron-plugin/ _index.md (the container page), its workflow (C3):
                         serving-a-plugin-call.md;
                         security/ _index.md (cards); threat-model.md (assumptions and scope, the trust boundaries,
                         every threat in one table), threats.md and controls.md (record pages), known-gaps.md,
                         reporting.md;
                         decisions/ _index.md (a record page, titled Decisions: the decisions that shape the system)
```

**A record is a section of a record page.** A requirement, a feature, an ADR, a threat and a control are records; a page of kind `requirement`, `feature`, `adr`, `threat` or `control` holds one or more of them, in ID order. A record's title is written once, as its heading, and its anchor is its ID in lower case: `## Run a feature file or a book {#req-f-008}`, so `ADR-0011` is `architecture/decisions/_index.md#adr-0011` and `FEAT-03` is `introduction/features.md#feat-03`. An element and an acceptance criterion have no section of their own: the page that defines them is in the File column, and the anchor is their ID as written (`#REQ-F-008.2`, `#ctr.report`).

| ID | Scheme | File |
|---|---|---|
| Functional requirement | `REQ-F-NNN` | a record of `introduction/requirements/functional.md` |
| Non-functional requirement, quality attribute | `NFR-<q>-NNN`, `<q>` one of `SEC` `OBS` `REL` `PRF` `MNT` | a record of `introduction/requirements/quality-attributes.md` |
| Non-functional requirement, constraint | `NFR-<q>-NNN`, `<q>` one of `PRT` `SUP` | a record of `introduction/requirements/constraints.md` |
| Acceptance criterion | `<requirement ID>.<n>`, `n` from 1 (`REQ-F-008.2`) | `[[extra.records.criteria]]` of its requirement's record |
| Feature | `FEAT-NN` | a record of `introduction/features.md` |
| ADR | `ADR-NNNN` | a record of `architecture/decisions/_index.md` when it shapes the system, of its container's `architecture/containers/<container>/design-decisions.md` when it shapes how that container works inside (today the Sauron CLI's only); the rule is in [CONSTITUTION.md](CONSTITUTION.md#adr-or-not). An ID is on one page and never changes with the page |
| Threat | `THR-NNN` | a record of `architecture/security/threats.md` |
| Control | `CTL-NNN` | a record of `architecture/security/controls.md` |
| Element | `ctx.<name>`, `ctr.<name>`, `cmp.<view>.<name>` with `<view>` one of `run` `int` `host` `sdk`; characters `[a-z0-9.]`, so a multi-word name is joined without a separator (`ctx.pluginauthor`, alias `ctx_pluginauthor`) | the view at its level: `ctx.` in `architecture/context.md`, `ctr.` in `architecture/containers/overview.md`, `cmp.run.` `cmp.int.` `cmp.host.` in `architecture/containers/sauron-cli/{running-a-collection,executing-a-step,hosting-plugins}.md`, `cmp.sdk.` in `architecture/containers/sauron-plugin/serving-a-plugin-call.md` |

### User-facing facts

A user-facing fact lives on one page of the site and in no README (the root [CONSTITUTION](../CONSTITUTION.md#x-documentation-and-decision-traceability)); a README or CONSTITUTION links the page by its address under `base_url`. The links go one way: no page of the site links or names a README or a CONSTITUTION outside its fenced blocks ([CONSTITUTION.md](CONSTITUTION.md#no-pointers-to-the-repository)). A change to one of these facts updates its page:

| Fact | Page | File |
|---|---|---|
| The glossary | [Concepts](https://raitonbl.github.io/sauron/introduction/concepts/#glossary) | `content/introduction/concepts.md` |
| Commands and flags, with signals | [Commands reference](https://raitonbl.github.io/sauron/use/commands/#commands-and-flags) | `content/use/commands.md` |
| The `show vocabulary` and `export vocabulary` commands | [Commands reference](https://raitonbl.github.io/sauron/use/commands/#the-vocabulary) | `content/use/commands.md` |
| Exit statuses | [Commands reference](https://raitonbl.github.io/sauron/use/commands/#exit-status) | `content/use/commands.md` |
| The web app the root command serves | [Commands reference](https://raitonbl.github.io/sauron/use/commands/#the-web-app) | `content/use/commands.md` |
| Units of test | [Writing scenarios](https://raitonbl.github.io/sauron/use/writing-scenarios/#units-of-test) | `content/use/writing-scenarios.md` |
| The language, with custom placeholders | [Writing scenarios](https://raitonbl.github.io/sauron/use/writing-scenarios/#the-language) | `content/use/writing-scenarios.md` |
| The sentences, placeholder types and dynamic values; the vocabulary document | [Language reference](https://raitonbl.github.io/sauron/use/language-reference/#the-vocabulary-document) | `content/use/language-reference.md` |
| Configuration | [Configuration reference](https://raitonbl.github.io/sauron/use/configuration/#configuration) | `content/use/configuration.md` |
| The report directory | [Report and telemetry](https://raitonbl.github.io/sauron/use/report-and-telemetry/#report-directory) | `content/use/report-and-telemetry.md` |
| Telemetry | [Report and telemetry](https://raitonbl.github.io/sauron/use/report-and-telemetry/#telemetry) | `content/use/report-and-telemetry.md` |
| What the SDK's packages offer a plugin author, a minimal plugin, describing a sentence, quoting | [Building a plugin](https://raitonbl.github.io/sauron/use/extend/building-a-plugin/#packages) | `content/use/extend/building-a-plugin.md` |
| The plugin contract: settings schema, protocol, versioning and releases | [The plugin contract](https://raitonbl.github.io/sauron/use/extend/plugin-contract/#settings-schema) | `content/use/extend/plugin-contract.md` |

A section that moved from a README keeps its README anchor as an explicit heading id on its page (`## Configuration {#configuration}`), which is what the links above name.

## Front matter

Every page has `title` (on one line), `description` (the lead, rendered large, 20 to 240 characters), `weight`, optionally `aliases` (see [Redirects](#redirects)) and `draft = true` at the top level (a section that is a page of the site adds the keys of [The theme](#the-theme)), and:

```toml
[extra]
kind     = "narrative"   # narrative | requirement | feature | view | adr | threat | control
audience = ["operator"]  # 1+ of: non-technical product-manager product-owner operator developer plugin-author security
level    = "detail"      # overview | detail | reference
```

A page of kind `requirement`, `feature`, `adr`, `threat` or `control` is a record page: its `[extra]` holds `kind`, `audience`, `level` and 1+ `[[extra.records]]` tables, and the keys of the kind are keys of each record. No page has `[taxonomies]`: a link is a key of a record.

| Kind | `[extra]` adds | The links written here |
|---|---|---|
| narrative | `listing`, the table generated under the body: `requirements` on `introduction/requirements/_index.md`, `threats` on `architecture/security/threat-model.md` | none |
| view | `view` (c1, c2, c3, sequence, state, dfd), `diagram`; on a view that defines elements (System context, Containers > Overview, the four workflow pages with a C3 view), `[[extra.elements]]` tables with `id`, `name`, `type`, `role`, and optionally `details` (inline Markdown, the technology first) and `page` (the content path of the page that covers the element, optionally with the `#<anchor>` of a section of it: `architecture/containers/overview.md#report-directory`, `use/configuration.md#configuration`; a container page by its section's file, `architecture/containers/sauron-cli/_index.md`). In the generated element table an element's name links its `page`; without one it is plain text | none |

| Kind | Each `[[extra.records]]` table has | The links written in the record |
|---|---|---|
| requirement | `id`, `area`, `priority` (must, should, could, unset), then 1+ `[[extra.records.criteria]]` tables (below); no `status` | none |
| feature | `id`; optionally `acceptance`, the IDs of the criteria it is accepted by, each a criterion of a requirement it lists; no `status` | `requirements` (1+), `elements` (1+) |
| adr | `id`, `status` (proposed, accepted, deprecated, superseded), `date`, `dated_by` (commit, writing), `supersedes` | `requirements`, `elements` (1+; on a container's Design decisions page, 1+ of them a component of that container) |
| threat | `id`, `boundary` (TB-1 to TB-5), `stride` (S, T, R, I, D, E), `status` (mitigated, partially-mitigated, accepted-gap); `likelihood` and `impact` (low, medium, high) only when the user rates the threat | `elements` (1+) |
| control | `id`, `status` (implemented, partial) | `threats` (1+), `requirements`, `elements` (1+: the components that implement it) |

A record page, with one record of a requirement. The record's lead is its EARS statement, and its acceptance criteria are data:

````toml
+++
title = "Functional requirements"
description = "The functional requirements: what Sauron does for you, each stated as one sentence with its acceptance criteria."
weight = 1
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

- **The body of a record page** opens with a paragraph of 20 words or more; then every `##` heading is a record, `## <title> {#<id in lower case>}`, in the order of `[[extra.records]]`, which is ID order (by scheme, then by number), and nothing follows the last record. The first block under a heading is one paragraph of 20 to 240 characters, the record's lead; a record's section has 20 words or more. An ADR's section then has `### Context`, `### Decision`, `### Alternatives considered` and `### Consequences`, each with text; a threat's and a control's headings are in [CONSTITUTION.md](CONSTITUTION.md#threats), and what a feature's section holds in [CONSTITUTION.md](CONSTITUTION.md#features). No record is a draft.
- **The `record_page` component of `macros.html` splits a record page's HTML at each `<h2 id="`**: chunk *n* is record *n*, and a chunk whose id is not that record's ID in lower case fails the build. `config.toml` therefore leaves `insert_anchor_links` unset.
- A criterion has exactly these four keys, each a non-empty string, and reads "Given {given}, when {when}, then {then}." The templates render a requirement's criteria at the end of its record, one block per criterion anchored at its ID, with its ID as a chip. A feature record with `acceptance` ends its section with the heading `### Acceptance {#<its ID in lower case>-acceptance}` (`feat-03-acceptance`), written in the body so that the page's contents list it; the templates print under it each listed criterion's sentence, linked to it. The build fails when such a record lacks that closing heading, or has it with no `acceptance`.
- No front matter key holds a repository path, and no template builds a repository link: `check.py` (R1) refuses `rules` on a record and `source` on an element, the two keys that held one. An ADR states the rule it sets in its own text. The two repository links a page may make, both written in a body, are in [CONSTITUTION.md](CONSTITUTION.md#no-pointers-to-the-repository); `check.py` (R15) refuses any other, and, outside fenced blocks, the words README and CONSTITUTION, in any case, and the file names `ARCHITECTURE.md`, `DECISIONS.md` and `AGENTS.md`, in capitals, in a page's body or front matter. `[extra] github` in `config.toml` is the repository's address; the checker recognises a repository link by its owner and name, on any GitHub host.
- The root `_index.md` is the landing page and has no body, no `template` and no `weight`: its keys are `title`, `description` (the one line under the title), `sort_by`, `aliases` and `[extra.devlab.home]`, whose `blocks` are DevLab's landing blocks: `{ type = "hero" }`, which prints the title and the description, and `{ type = "features", items = […] }`, one card per item, each with `title`, `description` and `path` (an `@/` path; one that names no file fails the build). A section `_index.md` below the root is one of the two shapes of [The theme](#the-theme).
- `config.toml` defines no taxonomy. The templates generate the other side of each written link by scanning the records of `introduction/features.md`, the two ADR pages, `architecture/security/threats.md` and `architecture/security/controls.md` (the `linkers` component of `macros.html`): "Delivered by", "Decided in" and "Controls" in the related box of the target record, "Superseded by" on a replaced ADR, and "Linked from:", the last line of an element's Details cell in a view's element table. Each generated link is the record's title, to its anchor on its page.
- The table of Requirements (`listing = "requirements"`) lists the records of the three requirement pages under one group row per page. Its "Delivered by" cell lists the features that list the requirement. For a requirement no feature lists, it shows what R4 accepts for it, under the label the requirement's own record uses: `Controls:` and its controls, else `Decided in:` and its ADRs. No cell is empty.
- The trust boundaries: TB-1 the operator's host and inputs into the `sauron` process; TB-2 `sauron` and a plugin process; TB-3 `sauron` and the Git hosts and engines; TB-4 `sauron` and downloaded content; TB-5 `sauron` and its outputs. A threat's `boundary` renders as a link, in its related box and in the Boundary column of the threat table, to that boundary's heading on `architecture/security/threat-model.md`: the five headings there carry the ids `{#tb-1}` to `{#tb-5}`, the boundary's ID in lower case.
- `note` of `[extra.devlab.footer]` in `config.toml` is shown in every footer and must be "Sauron " and the `version` in [cli/package.json](../cli/package.json), because Zola cannot read a file outside the site; `check.py` (R10) fails when they differ.

## Components in content

Zola 0.23 has no shortcodes: a page calls Tera components. DevLab's come first, by their `devlab.` name; the site's own are the three of `templates/shortcodes/`. A page calls these five only; the rule on adding one is in [CONSTITUTION.md](CONSTITUTION.md#the-site).

| DevLab's call | Renders |
|---|---|
| `{% <devlab.details summary="For engineers"> %}…{% </devlab.details> %}` | A collapsed block, titled by `summary` |
| `{% <devlab.callout type="tip" title="Takeaways"> %}…{% </devlab.callout> %}` | The Takeaways callout: at most three bullets, which `check.py` (R8) checks. One on a narrative page that is not `reference`, one per record of Features, never on a view |
| `{% <devlab.callout type="warning" title="…"> %}…{% </devlab.callout> %}` | An aside; `type` is one of `info`, `warning`, `error`, `tip`, and any other renders as `info` |

| The site's call | Renders |
|---|---|
| `{{ <ref id="ADR-0011" /> }}` | A name, linked: a record's title, to its anchor on its page (`#adr-0011`, `#feat-03`); for a criterion (`REQ-F-008.2`), "<requirement title>, criterion <n>" linked to `#<id>` on its requirement's page; an element's name, to its `page` when it has one, else to its defining view at `#<id>`. The ID is not printed; an unknown ID, or a criterion its requirement does not define, fails the build. A content component cannot load a page, so `ref` reads the file that holds the ID as plain text: a record's name is its heading line, the one that ends with `{#<id in lower case>}` |
| `{{ <diagram src="c1-context" alt="…" /> }}` | `static/diagrams/<src>.svg` inlined, with an "Open full size" link |
| `{{ <vocabulary part="common" /> }}` | One part of the Language reference, from the four vocabulary documents (see [Vocabulary](#vocabulary)); `part` is one of `common`, `gitlab`, `github`, `ci`, `gitlab-ci`, `argo`, `types`, `values`. Only `use/language-reference.md` calls it |

A `ref` renders inside the body of a `devlab.details` or `devlab.callout` block. A fenced code block needs no call: DevLab adds its language label and its copy button. The templates print every chip through `devlab.badge` (in `macros.html`). `check.py` (R11) refuses the three calls the site no longer has: `<deep`, `<takeaways` and `<callout`.

## Adding a page or a record

A page: copy the exemplar of its kind. A record: add its `[[extra.records]]` table and its `## <title> {#<id in lower case>}` section to its page, both at its place in ID order, with the next free ID of its scheme. Then run `make docs/check`.

| Kind | Exemplar | Then |
|---|---|---|
| requirement (a record) | the first record of `introduction/requirements/functional.md`, `quality-attributes.md` or `constraints.md` there | Add an `NFR` to the page of its set (its `<q>`); write the statement as the lead and 1+ `[[extra.records.criteria]]`, numbered from 1; write no Acceptance section and no link list. Link a `REQ-F` from a feature and an `NFR` from a feature, control or ADR, never from itself |
| feature (a record) | the first record of `introduction/features.md` | List the requirements it satisfies and the elements that realise it, and in `acceptance` the criteria it is accepted by; write its lead, its user story, an example, its own Takeaways callout and `### Behaviour`, and, when it has `acceptance`, end its section with `### Acceptance {#<its ID in lower case>-acceptance}` (the rules are in [CONSTITUTION.md](CONSTITUTION.md#features)) |
| view | `architecture/context.md` | Add the `.puml` view and render it (see Diagrams); define the elements at that level in `[[extra.elements]]`, or, when it only reuses elements defined elsewhere (`architecture/containers/sauron-cli/_index.md`), write the Elements table in Markdown with the same four columns and each element by `ref`. A view that does both (Containers > Overview) writes the rows of the elements it shows and does not define in Markdown right after the prose, and the generated table of those it defines closes the page ([CONSTITUTION.md](CONSTITUTION.md#views)) |
| workflow page | `architecture/containers/sauron-cli/running-a-collection.md` | Put it in its container's section (`containers/<container>/`, whose `_index.md` is the container page); kind `view`, `view = "c3"` and its C3 view as `diagram`, its sequence under `## The sequence`, its components in `[[extra.elements]]` under a `cmp.<view>.` prefix of their own, which needs the steps of a new element prefix below (the shape is in [CONSTITUTION.md](CONSTITUTION.md#views)); end its body with `## Decisions this workflow follows {#decisions}`, one list item per decision its sequence follows, by `ref`; add a line for it to the container page's `## Workflows` |
| adr (a record) | the first record of `architecture/decisions/_index.md` | Choose its page by [CONSTITUTION.md](CONSTITUTION.md#adr-or-not). Date it from the introducing commit (`git log --reverse --date=short --format='%ad' -S'<symbol>' -- <path> \| head -1`, `dated_by = "commit"`), otherwise the writing date (`dated_by = "writing"`); write it once the user has given its alternatives. Its Decision states the rule it sets in its own words and links pages of the site only, never a repository file ([CONSTITUTION.md](CONSTITUTION.md#adr-template)). A container's first such record also needs the page: `architecture/containers/<container>/design-decisions.md`, kind `adr`, and its path added to the three lists of ADR pages in `templates/macros.html` (in `home`, and in `linkers` for the kinds `adr` and `any`) |
| threat (a record) | the first record of `architecture/security/threats.md` | Name the boundary and the elements; with no control, `status = "accepted-gap"` and a line on `architecture/security/known-gaps.md` |
| control (a record) | the first record of `architecture/security/controls.md` | List the threats it mitigates (1+) and the components that implement it in `elements` (1+) |
| narrative | `introduction/overview.md` | Kind `narrative`; a Takeaways callout unless the level is `reference` |

A new sub-section needs its `_index.md` in one of the two shapes of [The theme](#the-theme), with `template = "docs.html"` and no `page_template`. A new collection needs three things: its top-level directory with a cards `_index.md` (`page_template = "doc-page.html"` included), its table in `config.toml` (`[extra.devlab.collections.<id>]` with `section = "<id>/_index.md"`, `<id>` the directory's name) and its link in the navigation (`{ collection = "<id>" }` in `links` of `[extra.devlab.navigation]`, at its place in the top bar). A page that replaces another lists the old URL in `aliases`, and so does a page or a section that moves: its own old address, beside the aliases it already has. A new ID scheme also needs a branch in the `home` component of `templates/macros.html`, which maps an ID to the file that holds it, and its entries in `SCHEMES` and `RECORD_PAGES` of `scripts/check.py` (an element prefix: `ELEMENT_ID`, `ELEMENT_FILES`, the page that defines it, and `ELEMENT_TEXT`, which finds an element ID typed in prose; a link key: `LINK_KEYS` and `LINK_PREFIX`). A new element prefix is also added to the `<view>` list of the Element row of the ID table in [Content](#content).

## Diagrams

`diagrams/model.puml` defines every C4 element once, as one procedure per element (`!procedure $ctr_cli()` wrapping `Container(ctr_cli, …)`); the alias is the element ID with dots as underscores. The model is by role: an element is what a system or container does for Sauron, and the products that play the role are its technology label (the Git Repository Server is GitHub or GitLab). A foreign system is one element and every view draws it whole: the model holds no container of a foreign system, and the roles a system provides (the Git repository and the built-in CI Workflow Engine of the Git Repository Server; the container registry, the npm registry, the Maven registry and the file server of Artifactory) are words in the table below the diagram of Containers > Overview, never elements. `style.puml` holds the shared skinparams, the trust boundary's tag and the fill of the foreign systems (`external_system`), darker than C4-PlantUML's so that its white text has a contrast of 4.5 to 1 or more. A C4 view includes both, calls the elements it shows, writes its own `Rel` lines and draws its legend inside the diagram (`SHOW_LEGEND()`); a sequence view draws none. Two views are plain PlantUML and include neither, because what they draw is no element of the architecture: `concepts` (the concepts) and `state-drain` (a state diagram of a run's states).

| View | Shows | Page |
|---|---|---|
| `c1-context` | Sauron and the people and systems around it | Architecture > System context |
| `c2-containers` | Sauron opened into its five containers, inside its boundary, with the operator and the three foreign systems the CLI reaches (the Git Repository Server, the CI Workflow Engine, Artifactory), each drawn whole | Containers > Overview |
| `c2-sauron-cli`, `c2-sauron-plugin` | one container Sauron owns and what it relates to | the container's page under Containers (Sauron CLI, Sauron plugin) |
| `c2-web-app`, `c2-report-directory`, `c2-container-runtime` | one container Sauron owns and what it relates to | the container's section of Containers > Overview |
| `c3-cli-run-pipeline`, `seq-run` | the components of a run and a run end to end | Sauron CLI > Running a book |
| `c3-cli-integration`, `seq-step` | the components of a step and one step | Sauron CLI > Executing a step |
| `c3-plugin-host`, `seq-plugin-start` | the components that host plugins; launch, settings, configure and close | Sauron CLI > Hosting plugins |
| `state-drain` | drain and cancel | Sauron CLI > Drain and cancel |
| `c3-plugin-sdk`, `seq-plugin-call` | the components of the SDK; one operation, from the matching step to the applied response | Sauron plugin > Serving a plugin call |
| `sec-trust-boundaries` | the five trust boundaries and what crosses each | Architecture > Security > Threat model |
| `concepts` | the concepts the other pages use | Introduction > Concepts |

`make docs/diagrams` renders every `.puml` except `model.puml` and `style.puml` with `-tsvg -nometadata` into `static/diagrams/`, and the SVGs are committed beside their sources. A page shows a view with the `diagram` component, scaled to the column's width with its proportions kept, reduced or enlarged; "Open full size" opens the SVG itself, at its own size.

## Vocabulary

`make docs/vocabulary` builds `cli/bin/sauron`, then runs `sauron export vocabulary --format yaml` for each configuration in `vocabulary/` (`gitlab`, `github`) and each engine (`ci`, `argo`), into `data/vocabulary/<repository>-<engine>.yaml`: four vocabulary documents. The configurations hold no token and no plugin; what the command does is on the site's [Commands reference](https://raitonbl.github.io/sauron/use/commands/#the-vocabulary), and the document's format on its [Language reference](https://raitonbl.github.io/sauron/use/language-reference/#the-vocabulary-document). Nothing generated is committed, because the documents carry the commit hash.

Zola builds `content/use/language-reference.md` from the four documents: under each of its headings the page calls the `vocabulary` component (`templates/shortcodes/vocabulary.html`), which loads them with `load_data`, so `zola build` and `zola check` fail without them. A sentence is keyed by its keyword and text, and its part is the documents that hold it:

| `part` | Prints |
|---|---|
| `common` | the sentences in all four documents, grouped under Given, When, Then |
| `gitlab`, `github` | the sentences in both documents of that Git host and in none of the other |
| `gitlab-ci` | the sentences in the document of GitLab with its own CI and in no other |
| `ci`, `argo` | the sentences in both documents of that engine and in none of the other; `argo`, the last part, also prints a sentence held in any other combination, naming its documents, so none is dropped |
| `types`, `values` | one table each, of the placeholder types and of the dynamic values; a type or value not in all four names its documents |

Every value the component prints is escaped (the descriptions hold `{{ … }}` and `<alias>`). The site hosts no vocabulary page: the four old addresses (`vocabulary/<repository>-<engine>/`) redirect to the Language reference.

## Workflow

1. Change pages, templates or views; render the diagrams after a `.puml` change and commit the SVGs with it.
2. `make docs/serve` to read the result, drafts included; `make docs/check` before committing.
3. CI: when `ci.yaml` calls `docs.yaml` is in the root README's [CI](../README.md#ci). Its jobs: `check` (installs Zola in the Go container, then `make docs/check`, which generates the vocabulary documents first), `diagrams` (in the pinned PlantUML image, `make docs/diagrams` with `PLANTUML` set to the image's own command, then `git status --porcelain docs/static/diagrams` must print nothing, so a stale or uncommitted SVG fails; an SVG with no `.puml` fails R9 of `check`), `build` (the same container and Zola, then `make docs/vocabulary docs/build`, uploaded as the Pages artifact) and, on `main` only, `deploy` to the `github-pages` environment, one deployment at a time (concurrency group `pages`). The deploy fails until GitHub Pages is enabled in the repository settings with GitHub Actions as its source, which is the repository owner's step.
