# Sauron documentation site

`docs/` is a [Zola](https://www.getzola.org/) website and release 1 of Sauron's documentation: what Sauron is, what it must do, what it offers, how it is built and why, how it is secured, and how to use and extend it, for seven audiences. Its address is <https://raitonbl.github.io/sauron>, where the `deploy` job publishes it from `main` once GitHub Pages is enabled in the repository settings with GitHub Actions as its source, the repository owner's step; until then that address serves nothing: read the pages with `make docs/serve`, or in their source, `content/<path>.md`. The rules every page follows are in [CONSTITUTION.md](CONSTITUTION.md); the vocabulary the pages use is the site's own page [Glossary](https://raitonbl.github.io/sauron/reference/glossary/) (`content/reference/glossary.md`). The site is also the one home of the user-facing facts: [User-facing facts](#user-facing-facts) names the page that holds each.

## Layout

```
docs/
├── config.toml           base_url, theme, search, link checker, [extra] github, and under [extra.devlab] the footer,
│                         the navigation and the collections (see The theme)
├── Makefile              the docs/* targets (see Commands)
├── themes/devlab-theme/  the DevLab theme, vendored unmodified (see The theme)
├── templates/            base.html (extends DevLab's), doc-page.html and docs.html (derived from DevLab's),
│                         partials/site/body.html, partials/page-heading-extra.html;
│                         Tera components: macros.html (the templates'),
│                         shortcodes/{ref,diagram,vocabulary,commands,configuration,glossary,term}.html (content's)
├── sass/site.scss        the web app's tokens mapped onto DevLab's properties, the fonts, then the styles of the site's own templates and components
├── content/              the pages (see Content)
├── diagrams/             model.puml, style.puml and one <view>.puml per diagram
├── adr/                  unpublished decision records, indexed by the root DECISIONS.md; Zola never reads them
├── static/diagrams/      the rendered SVGs, committed
├── static/fonts/         the latin faces and their licences; static/logo.png, static/favicon.png: the mark and the favicon
├── static/skills/        sauron-cli-project-management.zip, the Claude skill's zip, built (see The skill)
├── static/api/           the CLI's JSON Schemas and the web API's OpenAPI contract (web/v1/openapi.yaml), copied from cli/api/ so each is served at its $id, generated (see Commands)
├── vocabulary/           gitlab.yaml, github.yaml: credential-free configurations for `sauron export vocabulary`
├── data/glossary.toml    the glossary's terms, which the glossary and term components render (see Components in content)
├── data/vocabulary/      the four vocabulary documents the Language reference is built from, generated (see Vocabulary)
├── data/reference/       commands.yaml and configuration.yaml, which the Commands and Configuration references are built
│                         from, generated (see Commands and configuration)
├── skill/                sauron-cli-project-management/: the Claude skill's source, SKILL.md and references/ (see The skill)
└── scripts/              check.py (the checker), check_test.py, and skill.py (zips the skill)
```

Generated and git-ignored: `public/` (the built site), `data/vocabulary/` (the vocabulary documents), `data/reference/` (the commands and configuration documents), `static/api/` (the CLI's schemas and the web API's contract), `static/skills/` (the skill's zip) and `scripts/__pycache__/` (the bytecode Python writes for the checker's tests).

## Commands

Run them from the repo root (see the root README's [Commands](../README.md#commands)).

```sh
make docs/build        # the generated documents and the schemas, then the site into docs/public/, drafts left out
make docs/serve        # the generated documents and the schemas, then the site on a local server with the drafts, rebuilt on each change
make docs/check        # the generated documents and the schemas, then check_test.py, check.py --complete and zola check
make docs/diagrams     # every view in diagrams/ to static/diagrams/<view>.svg (needs Docker)
make docs/vocabulary   # builds the CLI with `make cli/compile` (no web app), then the four vocabulary documents
make docs/reference    # builds the CLI the same way, then the commands and the configuration documents
make docs/api          # clears static/api/, then copies cli/api/ into it as it is
make docs/skill        # zips skill/sauron-cli-project-management/ into static/skills/ (Python only)
```

`build`, `serve` and `check` run `vocabulary` and `reference` first, because the Language reference loads the vocabulary documents, the Commands and Configuration references load the reference documents, and Zola fails without them; so the three need Go as well, to build the CLI. They run `api` too: Zola copies `static/` to the site's root, so each schema under `cli/api/` is served at its `$id`, and the Vocabulary document and Commands references link them; the web API's contract, `cli/api/web/v1/openapi.yaml`, is served at `api/web/v1/openapi.yaml`, and the Web app page links it. They run `skill` too, since Install the Sauron skill links its zip, and `check` then validates the skill's example project with the binary. They refuse any Zola but the pinned one. `ZOLA` names the binary when the pinned one is not `zola` on the `PATH`: `make docs/build ZOLA=/path/to/zola-0.23.6`.

### The checker

`python3 docs/scripts/check.py` runs every rule below and takes `--only R5,R6` (those rules only), `--list-ids` (every defined ID, one per line: records, criteria, features and elements) and `--complete` (adds R4). `make docs/check` passes `--complete`, so a requirement nothing delivers fails it; R4's rules are named as `--complete --only R4,R7`. The checker's tests run alone from `docs/`: `python3 -m unittest scripts/check_test.py`. Each rule prints `R<n> <file>: <message>`; the rules it enforces are in [CONSTITUTION.md](CONSTITUTION.md).

| Rule | Refuses |
|---|---|
| R1 | Front matter with a missing, unknown or ill-typed key for its kind; a glossary term of `data/glossary.toml` without a unique `id`, a `term` and a `short`, or with a `page` that names no page or explicit anchor |
| R2 | An ID that is duplicated, ill-formed or defined outside the file its scheme names; a record page whose `##` sections are not its records in ID order |
| R3 | An ID a page names that no page defines; a criterion in `requirements`; an `acceptance` criterion of a requirement the feature does not list |
| R4 | With `--complete`: a functional requirement no feature lists, a non-functional one no feature, control or ADR lists |
| R5 | An ADR without its keys or without text under its four `###` headings |
| R6 | An element defined on a view page but not in `diagrams/model.puml`, or the reverse; a view that calls an element no page defines |
| R7 | A threat no control mitigates that is not an `accepted-gap`, or that Known gaps does not name |
| R8 | A Takeaways callout off the feature page, or of more than three bullets; a page with no lead or no audience |
| R9 | A diagram a page names with no `.puml`, a view no page shows, an SVG with no `.puml` |
| R10 | A footer note that is not "Sauron " and `cli/package.json`'s version; a relative link that is not a file of `static/` |
| R11 | `TODO`, `TBD` or `lorem`, the wording a release never carries, and a component the site does not have |
| R12 | A reference to a line of source; a `go` or `proto` block off the three code pages |
| R13 | A top-level directory that is not a registered, linked collection, or a collection with no directory; a section of neither shape; a page that shares its path with a section; a root page that is not the landing alone |
| R14 | A body under 20 words, a record page whose opening paragraph or record is under 20 words |
| R15 | The words README and CONSTITUTION, the names `ARCHITECTURE.md`, `DECISIONS.md` and `AGENTS.md`, a repository link but the two kept, and, off the code pages, a Go file or test name |
| R16 | A requirement without criteria, or a criterion without exactly `id`, `given`, `when` and `then`, numbered above the previous one |
| R17 | A view page with a Takeaways callout, a forbidden heading or a From and To table; an element ID in text outside `ref` |
| R18 | A link to `base_url` in a file outside `content/` (`SITE_LINKERS` of `check.py`) that names no page, or a fragment that names no anchor of it |
| R19 | A custom property of the `app-dark`, `app-light` or `app-base` mixins of `sass/site.scss` whose value differs from `webapp/src/styles/tokens.css` |
| R20 | A record the site publishes that also has a file under `adr/` |
| R21 | A record that cites a record of its own number or a higher one |
| R22 | A skill under `skill/` whose folder name is not kebab-case or holds `claude` or `anthropic`; with a `README.md`, no `SKILL.md`, a frontmatter `name` other than the folder's, a `description` of 1,024 characters or more or none, a `<` or `>` in the frontmatter, no `metadata`, or a body of 5,000 words or more; a link or a named `references/` or `assets/` path to no file; a backquoted tool name the MCP server's golden `tools.json` lacks; a `gherkin` block. A built zip that is not one folder, holds a `README.md`, or whose `metadata.version` is not `cli/package.json`'s |

## Pinned versions

| Tool | Pin | Used by |
|---|---|---|
| Zola | `ZOLA_VERSION` in `docs/Makefile`, and `zola@…` in the `site` job of `.github/workflows/docs.yaml` | `build`, `serve`, `check` |
| DevLab theme | `1.3`, the tag `v1.3` of `codeberg.org/RiPetitor/devlab-theme` (tag commit `6d2da15b83f4598d79f1dceb51e55a3f9a54ebd3`; MIT, `min_version = "0.23.6"`), in `themes/devlab-theme/`, held by the digest in [The theme](#the-theme) | every page |
| PlantUML | `PLANTUML_IMAGE` in `docs/Makefile`, and the `diagrams` job's container in `.github/workflows/docs.yaml`: bump both | `diagrams`: one image renders the same bytes on every machine |
| C4-PlantUML | `2.14.0`, the standard library bundled in that image (each view's `!include <C4/…>`) | every view |
| Python | 3.11 or later, standard library only (`tomllib`) | `check` |
| Go | the version `cli/go.mod` names (in CI, the Go container of the `check` and `build` jobs, pinned by digest: bump it with `cli/go.mod`) | `vocabulary` and `reference`, and so `build`, `serve` and `check` |
| Fonts | `@fontsource/inter`, `space-grotesk` and `jetbrains-mono` at the web app's pins in `webapp/package.json`, latin woff2 only, copied into `static/fonts/` with their OFL licences | every page |

The actions in `.github/workflows/docs.yaml` are pinned by SHA there, and its container images by digest.

## The theme

`themes/devlab-theme/` holds six paths of DevLab's `v1.3` archive, unmodified: `LICENSE`, `THIRD_PARTY_NOTICES.md` (the licences of what the theme bundles), `theme.toml`, `templates/`, `sass/` and `static/`. Nothing else of the archive is copied. The directory keeps that name, because DevLab's templates name each other by it (`devlab-theme/templates/…`). The copy is held by its digest:

```sh
(cd docs/themes/devlab-theme && find LICENSE THIRD_PARTY_NOTICES.md theme.toml templates sass static -type f | LC_ALL=C sort | xargs shasum -a 256 | shasum -a 256)
# e1d121ba9a769fae8a23ad347f48f735e5df2c9fc3126806c6ca9f5b871b3b37
```

An upgrade removes the directory, copies the six paths whole from the newer tag's archive, re-derives `doc-page.html` and `docs.html` (below), runs `make docs/check docs/build`, and writes the new version, tag, commit and digest here. It also checks that every DevLab property `site.scss` sets still exists in the new tag's `sass/`.

`config.toml` sets `theme = "devlab-theme"`, the two code colour themes (`light_theme` and `dark_theme` under `[markdown.highlighting]`: DevLab colours code inline), the footer (`[extra.devlab.footer]`: its `note`, and a link to the repository), the brand (`[extra.devlab.brand]`: the mark `logo.png`, the wordmark "sauron") and the navigation and collections below. Every other option of DevLab keeps the default of its `theme.toml`.

`templates/` holds:

| File in `templates/` | What it does |
|---|---|
| `base.html` | Extends DevLab's `base.html`; its two blocks are `head_extra` (the PNG favicon) and `extra_styles` (links `site.css` after the theme's styles) |
| `doc-page.html` | The layout of a page. DevLab's file of the same name with one line replaced: where DevLab prints `page.content`, it prints `partials/site/body.html` for the page, and sets `devlab_enhancement_content` to that body, so DevLab loads its table and copy scripts for a generated table too |
| `docs.html` | The layout of a section. DevLab's file of the same name with one region replaced (its two blocks that print `section.content`, and the cards between them): a section with a body prints `partials/site/body.html` for the section, in the same way; one without prints DevLab's cards (`partials/docs-overview.html`) |
| `partials/site/body.html` | The body of a page of the site: a record page's records (the `record_page` component), else its content; then a view's element table, or the table a page's `listing` names |
| `partials/page-heading-extra.html` | A slot DevLab includes under a page's description: the chips (its audiences) of a page that has a `kind` |
| `macros.html` | The templates' components: the records, their chips, related boxes and criteria, the element table, the generated tables and links |
| `shortcodes/ref.html`, `shortcodes/diagram.html`, `shortcodes/vocabulary.html`, `shortcodes/commands.html`, `shortcodes/configuration.html`, `shortcodes/glossary.html`, `shortcodes/term.html` | The site's content components (see [Components in content](#components-in-content)) |

`doc-page.html` and `docs.html` are derived from DevLab's files of the same name at the pinned tag and differ from them only by that line and that region; an upgrade of the theme re-derives both. The root page uses DevLab's `index.html`. Kept as DevLab ships them: the header, the sidebar, the on-page contents, the breadcrumbs and previous and next of a page, search (`search_index.en.js`, elasticlunr), the light, dark and system colour modes and their toggle (DevLab's behaviour, but not its colours, fonts or brand), the code blocks with their language label and copy button, and the footer.

**Colours and fonts.** Four points. (1) `site.scss` copies the app's tokens and maps them onto DevLab's properties under DevLab's three mode selectors, with a print block last. (2) Callout and badge text stays the text colour, and the state colours go on edges and borders. (3) The fonts are self-hosted, with relative URLs because `base_url` has a path. (4) `logo.png` and `favicon.png` are `sips -z` exports of `webapp/src/assets/logo.png`.

**Navigation.** A top-level directory of `content/` is a collection: `getting-started`, `concepts`, `tasks`, `tutorials`, `reference`, `specification`. `config.toml` registers each and links it in the top bar, after Home:

```toml
[extra.devlab.navigation]
links = [
  { name = "Home", path = "/" },
  { collection = "getting-started" },
  { collection = "concepts" },
  { collection = "tasks" },
  { collection = "tutorials" },
  { collection = "reference" },
  { collection = "specification" },
]

[extra.devlab.collections.getting-started]
section = "getting-started/_index.md"
```

The top bar shows Home and the collections in that order (Home, Getting started, Concepts, Tasks, Tutorials, Reference, Specification), the current page's collection marked; a collection's link opens its root, a cards page except Getting started, which is a page of the site. Every page of a collection shows the collection's sidebar, headed by the collection's title: the section's pages in `weight` order, then its sub-sections in `weight` order. A sub-section with children is a group: its title opens the sub-section's own page and its children are nested beneath it, three levels at most (Concepts > Architecture > Sauron CLI). A sub-section with no child is a plain link, after the pages. The collections that hold pages have these sidebars; Getting started holds its own page only:

| Collection | Its sidebar, in order |
|---|---|
| Concepts | Overview, Units of test, The language, Configuration, Plugins, Projects, Web app, AI agents, Threat model, then the group Architecture (System context, Containers, and the groups Sauron CLI and Sauron plugin with their pages) |
| Tasks | Run a project, Run scenarios in order, Find a scenario's outcome, Set a plugin's settings, Connect an MCP client, Install the Sauron skill |
| Tutorials | First run, Build a plugin |
| Reference | Glossary, Commands, Configuration, Language, Vocabulary document, Report directory, Telemetry, Plugin SDK, Plugin contract, Permissions |
| Specification | Features, then the groups Requirements (Functional requirements, Quality attributes, Constraints), Decisions (the system decisions, Sauron CLI) and Security (Threats, Controls, Known gaps, Reporting a vulnerability) |

A record has no entry: it is a section of its page, and the on-page contents lists it by its title, its `###` headings beneath it. A page shows breadcrumbs and previous and next within its collection, across its sub-sections (the breadcrumbs of a page of a sub-section have three levels: Concepts, Architecture, the page); a section's page shows neither. The home page has no sidebar. `check.py` (R13) refuses a top-level directory that is not registered and linked once, and a registered collection with no directory.

**A section is one of two shapes.** Every section sorts by weight, and a `.md` file never shares its path with a section directory (`sauron-cli.md` beside `sauron-cli/`): the two would show twice in the sidebar.

A cards page has exactly these keys, a description of 20 to 240 characters, no body and no `[extra]`; DevLab draws its title, its description and one card per child (the child's title and description). The cards pages are the roots of Concepts, Tasks, Tutorials, Reference and Specification, `concepts/architecture/_index.md` (Architecture) and `specification/security/_index.md` (Security):

```toml
+++
title = "Concepts"
description = "The ideas behind Sauron: how it is built, where its threats lie, and how the units it runs fit together."
weight = 20
sort_by = "weight"
template = "docs.html"                   # without it a section renders no sidebar
page_template = "doc-page.html"          # on a collection root only: the layout of every page beneath it
+++
```

A page of the site has the same keys, then `[extra]` and a body as any page of its kind (see [Front matter](#front-matter)); its URL is the section's. They are `getting-started/_index.md` (Getting started, a task page and the root of its collection, so it also has `page_template`), `specification/requirements/_index.md` (Requirements, a reference page that ends with the table of every requirement), `specification/decisions/_index.md` (Decisions, a record page) and the two container pages, `concepts/architecture/sauron-cli/_index.md` and `concepts/architecture/sauron-plugin/_index.md` (views), which hold their workflow pages; Decisions also holds the Sauron CLI's decisions page.

## Content

A file exists once its page is written.

```
content/
├── _index.md            the landing page: one line and seven cards (Understand, Install, Try, Do, Look up, What it
│                        must do, Run safely)
├── getting-started/     _index.md (a task page: build and check the binary, and per audience where to start)
├── concepts/            _index.md (cards); overview.md (the problem, what Sauron does, one run end to end),
│                        units-of-test.md (one diagram: projects, feature files, groups), the-language.md,
│                        configuration.md, plugins.md, projects.md, web-app.md, ai-agents.md (the MCP tools), threat-model.md (assumptions and scope, the
│                        trust boundaries, every threat in one table);
│                        architecture/ _index.md (cards), system-context.md (System context, C1), containers.md
│                        (C2: the table of the operator and the foreign systems with the roles each provides, then
│                        a section for each of the web app, the report directory and the container runtime);
│                        architecture/sauron-cli/ _index.md (the container page), its workflows (C3):
│                        running-a-project.md, executing-a-step.md, hosting-plugins.md, drain-and-cancel.md;
│                        architecture/sauron-plugin/ _index.md (the container page), its workflow (C3):
│                        serving-a-plugin-call.md
├── tasks/               _index.md (cards); run-a-project.md, run-scenarios-in-order.md,
│                        find-a-scenarios-outcome.md, set-a-plugins-settings.md, connect-an-mcp-client.md,
│                        install-the-sauron-skill.md
├── tutorials/           _index.md (cards); first-run.md, build-a-plugin.md
├── reference/           _index.md (cards); glossary.md (its terms from data/glossary.toml), commands.md and
│                        configuration.md (their generated parts from the binary, see Commands and
│                        configuration), language.md (generated from the
│                        vocabulary documents, see Vocabulary), vocabulary-document.md, report-directory.md,
│                        telemetry.md, plugin-sdk.md, plugin-contract.md, permissions.md
└── specification/       _index.md (cards); features.md (a record page: the features);
                         requirements/ _index.md (Requirements: every requirement in one table), then the record
                         pages: functional.md, quality-attributes.md, constraints.md;
                         decisions/ _index.md (a record page, titled Decisions: the decisions that shape the
                         system), sauron-cli.md (a record page: the decisions that shape how the CLI works inside);
                         security/ _index.md (cards); threats.md and controls.md (record pages), known-gaps.md,
                         reporting.md
```

**A record is a section of a record page.** A requirement, a feature, an ADR, a threat and a control are records; a page of kind `requirement`, `feature`, `adr`, `threat` or `control` holds one or more of them, in ID order. A record's title is written once, as its heading, and its anchor is its ID in lower case: `## Run a feature file or a project {#req-f-008}`, so `ADR-0010` is `specification/decisions/_index.md#adr-0010` and `FEAT-03` is `specification/features.md#feat-03`. An element and an acceptance criterion have no section of their own: the page that defines them is in the File column, and the anchor is their ID as written (`#REQ-F-008.2`, `#ctr.report`).

| ID | Scheme | File |
|---|---|---|
| Functional requirement | `REQ-F-NNN` | a record of `specification/requirements/functional.md` |
| Non-functional requirement, quality attribute | `NFR-<q>-NNN`, `<q>` one of `SEC` `OBS` `REL` `PRF` `MNT` | a record of `specification/requirements/quality-attributes.md` |
| Non-functional requirement, constraint | `NFR-<q>-NNN`, `<q>` one of `PRT` `SUP` | a record of `specification/requirements/constraints.md` |
| Acceptance criterion | `<requirement ID>.<n>`, `n` from 1 (`REQ-F-008.2`) | `[[extra.records.criteria]]` of its requirement's record |
| Feature | `FEAT-NN` | a record of `specification/features.md` |
| ADR | `ADR-NNNN` | a record of `specification/decisions/_index.md`, or of its container's `specification/decisions/<container>.md`, by [CONSTITUTION.md](CONSTITUTION.md#adr-or-not). An ID is on one page and never changes with the page |
| Threat | `THR-NNN` | a record of `specification/security/threats.md` |
| Control | `CTL-NNN` | a record of `specification/security/controls.md` |
| Element | `ctx.<name>`, `ctr.<name>`, `cmp.<view>.<name>` with `<view>` one of `run` `int` `host` `sdk`; characters `[a-z0-9.]`, so a multi-word name is joined without a separator (`ctx.pluginauthor`, alias `ctx_pluginauthor`) | the view at its level: `ctx.` in `concepts/architecture/system-context.md`, `ctr.` in `concepts/architecture/containers.md`, `cmp.run.` `cmp.int.` `cmp.host.` in `concepts/architecture/sauron-cli/{running-a-project,executing-a-step,hosting-plugins}.md`, `cmp.sdk.` in `concepts/architecture/sauron-plugin/serving-a-plugin-call.md` |

### User-facing facts

The page that holds each user-facing fact ([CONSTITUTION.md](CONSTITUTION.md#which-source-wins)); a change to one of these facts updates its page:

| Fact | Page | File |
|---|---|---|
| The glossary | [Glossary](https://raitonbl.github.io/sauron/reference/glossary/) | `content/reference/glossary.md`, its terms in `data/glossary.toml` |
| Commands and flags, with signals | [Commands](https://raitonbl.github.io/sauron/reference/commands/) | `content/reference/commands.md`, its options generated from the binary |
| The `show vocabulary` and `export vocabulary` commands | [Commands](https://raitonbl.github.io/sauron/reference/commands/#the-vocabulary) | `content/reference/commands.md` |
| Exit statuses | [Commands](https://raitonbl.github.io/sauron/reference/commands/#exit-status) | `content/reference/commands.md` |
| The web app the root command serves | [Web app](https://raitonbl.github.io/sauron/concepts/web-app/) | `content/concepts/web-app.md` |
| The MCP tools and how an AI agent reaches them | [AI agents](https://raitonbl.github.io/sauron/concepts/ai-agents/) | `content/concepts/ai-agents.md` |
| How to connect an MCP client | [Connect an MCP client](https://raitonbl.github.io/sauron/tasks/connect-an-mcp-client/) | `content/tasks/connect-an-mcp-client.md` |
| The Claude skill and how to install it | [Install the Sauron skill](https://raitonbl.github.io/sauron/tasks/install-the-sauron-skill/) | `content/tasks/install-the-sauron-skill.md`; the skill's source is `skill/` |
| Units of test | [Units of test](https://raitonbl.github.io/sauron/concepts/units-of-test/) | `content/concepts/units-of-test.md` |
| The language, with custom placeholders | [The language](https://raitonbl.github.io/sauron/reference/language/#the-language) | `content/reference/language.md` |
| The sentences, placeholder types and dynamic values | [Language](https://raitonbl.github.io/sauron/reference/language/) | `content/reference/language.md`, generated from the vocabulary documents |
| The vocabulary document | [Vocabulary document](https://raitonbl.github.io/sauron/reference/vocabulary-document/) | `content/reference/vocabulary-document.md` |
| Configuration | [Configuration](https://raitonbl.github.io/sauron/reference/configuration/#configuration) | `content/reference/configuration.md`, its keys generated from the binary |
| A project's index and values file | [The project's files](https://raitonbl.github.io/sauron/reference/configuration/#project-files) | `content/reference/configuration.md` |
| The report directory | [Report directory](https://raitonbl.github.io/sauron/reference/report-directory/) | `content/reference/report-directory.md` |
| Telemetry | [Telemetry](https://raitonbl.github.io/sauron/reference/telemetry/) | `content/reference/telemetry.md` |
| What the SDK's packages offer a plugin author, describing a sentence, quoting | [Plugin SDK](https://raitonbl.github.io/sauron/reference/plugin-sdk/#packages) | `content/reference/plugin-sdk.md` |
| A minimal plugin | [Build a plugin](https://raitonbl.github.io/sauron/tutorials/build-a-plugin/) | `content/tutorials/build-a-plugin.md` |
| The plugin contract: settings schema, protocol, versioning and releases | [The plugin contract](https://raitonbl.github.io/sauron/reference/plugin-contract/#settings-schema) | `content/reference/plugin-contract.md` |
| The permissions each credential needs | [Permissions](https://raitonbl.github.io/sauron/reference/permissions/) | `content/reference/permissions.md` |

## Front matter

Every page has `title` (on one line), `description` (the lead, rendered large, 20 to 240 characters), `weight` (a multiple of 10) and optionally `draft = true` at the top level (a section that is a page of the site adds the keys of [The theme](#the-theme)), and:

```toml
[extra]
kind     = "concept"     # concept | task | tutorial | reference | requirement | feature | view | adr | threat | control
audience = ["operator"]  # 1+ of: non-technical product-manager product-owner operator developer plugin-author security
```

A page of kind `requirement`, `feature`, `adr`, `threat` or `control` is a record page: its `[extra]` holds `kind`, `audience` and 1+ `[[extra.records]]` tables, and the keys of the kind are keys of each record. No page has `[taxonomies]`: a link is a key of a record.

| Kind | `[extra]` adds | The links written here |
|---|---|---|
| concept, reference | `listing`, the table generated under the body: `requirements` on `specification/requirements/_index.md`, `threats` on `concepts/threat-model.md` | none |
| task, tutorial | nothing | none |
| view | `view` (c1, c2, c3, sequence, state, dfd), `diagram`; on a view that defines elements (System context, Architecture > Containers, the four workflow pages with a C3 view), `[[extra.elements]]` tables with `id`, `name`, `type`, `role`, and optionally `details` (inline Markdown, the technology first) and `page` (the content path of the page that covers the element, optionally with the `#<anchor>` of a section of it: `concepts/architecture/containers.md#report-directory`, `reference/configuration.md#configuration`; a container page by its section's file, `concepts/architecture/sauron-cli/_index.md`). In the generated element table an element's name links its `page`; without one it is plain text | none |

| Kind | Each `[[extra.records]]` table has | The links written in the record |
|---|---|---|
| requirement | `id`, `area`, `priority` (must, should, could, unset), then 1+ `[[extra.records.criteria]]` tables (below); no `status` | none |
| feature | `id`; optionally `acceptance`, the IDs of the criteria it is accepted by, each a criterion of a requirement it lists; no `status` | `requirements` (1+), `elements` (1+) |
| adr | `id`, `status` (proposed, accepted), `date` | `requirements`, `elements` (1+; on a container's page under Decisions, 1+ of them a component of that container) |
| threat | `id`, `boundary` (TB-1 to TB-5), `stride` (S, T, R, I, D, E), `status` (mitigated, partially-mitigated, accepted-gap); `likelihood` and `impact` (low, medium, high) only when the user rates the threat | `elements` (1+) |
| control | `id`, `status` (implemented, partial) | `threats` (1+), `requirements`, `elements` (1+: the components that implement it) |

A record page, with one record of a requirement. The record's lead is its EARS statement, and its acceptance criteria are data:

````toml
+++
title = "Functional requirements"
description = "The functional requirements: what Sauron does for you, each stated as one sentence with its acceptance criteria."
weight = 1

[extra]
kind = "requirement"                       # every record of the page is of this kind
audience = ["product-owner", "operator", "developer", "plugin-author"]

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

## Run a feature file or a project {#req-f-008}

When `sauron run <path> <report-dir>` is given a feature file or a project, the CLI shall … (the lead)

The rest of the record's section.
````

- **The body of a record page** opens with a paragraph; then every `##` heading is a record, `## <title> {#<id in lower case>}`, in the order of `[[extra.records]]`, which is ID order (by scheme, then by number), and nothing follows the last record. The first block under a heading is one paragraph of 20 to 240 characters, the record's lead. What each kind's section holds: [CONSTITUTION.md](CONSTITUTION.md#adr-template) for an ADR, [Threats](CONSTITUTION.md#threats) and [Features](CONSTITUTION.md#features).
- **The `record_page` component of `macros.html` splits a record page's HTML at each `<h2 id="`**: chunk *n* is record *n*, and a chunk whose id is not that record's ID in lower case fails the build. `config.toml` therefore leaves `insert_anchor_links` unset.
- A criterion has exactly these four keys, each a non-empty string, and reads "Given {given}, when {when}, then {then}." The templates render a requirement's criteria at the end of its record, one block per criterion anchored at its ID, with its ID as a chip. The Acceptance heading of a feature record ([CONSTITUTION.md](CONSTITUTION.md#ids)) is written in the body so that the page's contents list it; the templates print under it each listed criterion's sentence, linked to it. The build fails when such a record lacks that closing heading, or has it with no `acceptance`.
- No front matter key holds a repository path, and no template builds a repository link; what a page may link is in [CONSTITUTION.md](CONSTITUTION.md#no-pointers-to-the-repository). `[extra] github` in `config.toml` is the repository's address; the checker recognises a repository link by its owner and name, on any GitHub host.
- The root `_index.md` is the landing page and has no body, no `template` and no `weight`: its keys are `title`, `description` (the one line under the title), `sort_by` and `[extra.devlab.home]`, whose `blocks` are DevLab's landing blocks: `{ type = "hero" }`, which prints the title and the description, and `{ type = "features", items = […] }`, one card per item, each with `title`, `description` and `path` (an `@/` path; one that names no file fails the build). A section `_index.md` below the root is one of the two shapes of [The theme](#the-theme).
- `config.toml` defines no taxonomy. The templates generate the other side of each written link by scanning the records of `specification/features.md`, the two ADR pages, `specification/security/threats.md` and `specification/security/controls.md` (the `linkers` component of `macros.html`): "Delivered by", "Decided in" and "Controls" in the related box of the target record, and "Linked from:", the last line of an element's Details cell in a view's element table. Each generated link is the record's title, to its anchor on its page.
- The table of Requirements (`listing = "requirements"`) lists the records of the three requirement pages under one group row per page. Its "Delivered by" cell lists the features that list the requirement. For a requirement no feature lists, it shows what R4 accepts for it, under the label the requirement's own record uses: `Controls:` and its controls, else `Decided in:` and its ADRs. No cell is empty.
- The trust boundaries: TB-1 the operator's host and inputs into the `sauron` process; TB-2 `sauron` and a plugin process; TB-3 `sauron` and the Git hosts and engines; TB-4 `sauron` and downloaded content; TB-5 `sauron` and its outputs. A threat's `boundary` renders as a link, in its related box and in the Boundary column of the threat table, to that boundary's heading on `concepts/threat-model.md`: the five headings there carry the ids `{#tb-1}` to `{#tb-5}`, the boundary's ID in lower case.
- `note` of `[extra.devlab.footer]` in `config.toml` is shown in every footer and must be "Sauron " and the `version` in [cli/package.json](../cli/package.json), because Zola cannot read a file outside the site; `check.py` (R10) fails when they differ.

## Components in content

Zola 0.23 has no shortcodes: a page calls Tera components. DevLab's come first, by their `devlab.` name; the site's own are those of `templates/shortcodes/`. A page calls these only; the rule on adding one is in [CONSTITUTION.md](CONSTITUTION.md#the-site).

| DevLab's call | Renders |
|---|---|
| `{% <devlab.details summary="For engineers"> %}…{% </devlab.details> %}` | A collapsed block, titled by `summary` |
| `{% <devlab.callout type="tip" title="Takeaways"> %}…{% </devlab.callout> %}` | The Takeaways callout: at most three bullets, which `check.py` (R8) checks. One per record of Features, and on no other page |
| `{% <devlab.callout type="warning" title="…"> %}…{% </devlab.callout> %}` | An aside; `type` is one of `info`, `warning`, `error`, `tip`, and any other renders as `info` |

| The site's call | Renders |
|---|---|
| `{{ <ref id="ADR-0010" /> }}` | A name, linked: a record's title, to its anchor on its page (`#adr-0010`, `#feat-03`); for a criterion (`REQ-F-008.2`), "<requirement title>, criterion <n>" linked to `#<id>` on its requirement's page; an element's name, to its `page` when it has one, else to its defining view at `#<id>`. The ID is not printed; an unknown ID, or a criterion its requirement does not define, fails the build. A content component cannot load a page, so `ref` reads the file that holds the ID as plain text: a record's name is its heading line, the one that ends with `{#<id in lower case>}` |
| `{{ <diagram src="c1-context" alt="…" /> }}` | `static/diagrams/<src>.svg` inlined, with an "Open full size" link |
| `{{ <vocabulary part="common" /> }}` | One part of the Language reference, from the four vocabulary documents (see [Vocabulary](#vocabulary)); `part` is one of `common`, `gitlab`, `github`, `ci`, `gitlab-ci`, `argo`, `types`, `values`. Only `reference/language.md` calls it |
| `{{ <commands part="index" /> }}`, `{{ <commands path="sauron run" /> }}` | A generated part of the Commands reference, from `data/reference/commands.yaml` (see [Commands and configuration](#commands-and-configuration)): `part="index"`, one table of every command with its short help; `path`, that command's synopsis, its help, its options, then the options its parents pass down. An unknown path, or neither argument, fails the build. Only `reference/commands.md` calls it |
| `{{ <configuration /> }}` | The key table of the Configuration reference, from `data/reference/configuration.yaml`: each key with its type, its default and its environment variable; a secret key shows a "secret" badge and no default. Only `reference/configuration.md` calls it |
| `{{ <glossary /> }}` | The table of the Glossary, from `data/glossary.toml`: one row per term, sorted by term and anchored at its `id`, the term linked to its `page` when it has one, and its `short` meaning as inline Markdown. Only `reference/glossary.md` calls it |
| `{{ <term id="project" text="projects" /> }}` | `text`, linked to the `page` that defines the term, else to its row of the Glossary (`#<id>`), with the term's `short` meaning as the link's plain-text title; no script. An unknown id fails the build. A page that uses a term it does not define calls it, or links the defining page; it cannot be called inside a `{% raw %}` block |

A `ref` renders inside the body of a `devlab.details` or `devlab.callout` block. A fenced code block needs no call: DevLab adds its language label and its copy button. The templates print every chip through `devlab.badge` (in `macros.html`).

## Adding a page or a record

A page: copy the exemplar of its kind. A record: add its `[[extra.records]]` table and its `## <title> {#<id in lower case>}` section to its page, both at its place in ID order, with the next free ID of its scheme. Then run `make docs/check`.

| Kind | Exemplar | Then |
|---|---|---|
| requirement (a record) | the first record of `specification/requirements/functional.md`, `quality-attributes.md` or `constraints.md` there | Add an `NFR` to the page of its set (its `<q>`); write the statement as the lead and 1+ `[[extra.records.criteria]]`, numbered from 1; write no Acceptance section and no link list. Link a `REQ-F` from a feature and an `NFR` from a feature, control or ADR, never from itself |
| feature (a record) | the first record of `specification/features.md` | List the requirements it satisfies and the elements that realise it, and in `acceptance` the criteria it is accepted by; write its lead, its user story, an example, its own Takeaways callout and `### Behaviour`, and, when it has `acceptance`, end its section with `### Acceptance {#<its ID in lower case>-acceptance}` (the rules are in [CONSTITUTION.md](CONSTITUTION.md#features)) |
| view | `concepts/architecture/system-context.md` | Add the `.puml` view and render it (see Diagrams); define the elements at that level in `[[extra.elements]]`, or, when it only reuses elements defined elsewhere (`concepts/architecture/sauron-cli/_index.md`), write the Elements table in Markdown with the same four columns and each element by `ref`. A view that does both (Containers) writes the rows of the elements it shows and does not define in Markdown right after the prose, and the generated table of those it defines closes the page ([CONSTITUTION.md](CONSTITUTION.md#views)) |
| workflow page | `concepts/architecture/sauron-cli/running-a-project.md` | Put it in its container's section (`concepts/architecture/<container>/`, whose `_index.md` is the container page); kind `view`, `view = "c3"` and its C3 view as `diagram`, its sequence under `## The sequence`, its components in `[[extra.elements]]` under a `cmp.<view>.` prefix of their own, which needs the steps of a new element prefix below (the shape is in [CONSTITUTION.md](CONSTITUTION.md#views)); end its body with `## Decisions this workflow follows {#decisions}`, one list item per decision its sequence follows, by `ref`; add a line for it to the container page's `## The skill

`skill/sauron-cli-project-management/` is the source of the Claude skill that Install the Sauron skill offers: `SKILL.md` (the frontmatter, the critical rules, the workflow) and `references/` (one file per step). It is procedure, and restates only what [CONSTITUTION.md](CONSTITUTION.md#which-source-wins) allows; every other fact is a link to its page, which R18 resolves. It follows Anthropic's guide to building skills: a kebab-case folder named as the frontmatter's `name`, no `README.md`, a `description` under 1,024 characters with no angle brackets that says what the skill does, when to use it and when not to, and a body under 5,000 words.

`make docs/skill` runs `scripts/skill.py`, which writes `static/skills/sauron-cli-project-management.zip`: one folder, the source, `assets/example-project/` copied from `integration-test/testdata/project/smoke/`, and `metadata.version` stamped from `cli/package.json`. Entries are sorted, dated 1980-01-01 and of mode 0644, so the same tree gives the same bytes. Zola serves it at `skills/sauron-cli-project-management.zip`, and `make cli/release-assets` attaches it to each GitHub Release as `sauron-cli-project-management-<VERSION>.zip`. `make docs/check` validates the example project with the binary and `vocabulary/gitlab.yaml`, and R22 checks the source and the zip.

## Workflows` |
| adr (a record) | the first record of `specification/decisions/_index.md` | Choose its page by [CONSTITUTION.md](CONSTITUTION.md#adr-or-not). Date it from the introducing commit (`git log --reverse --date=short --format='%ad' -S'<symbol>' -- <path> \| head -1`), otherwise the writing date; write it once the user has given its alternatives. Its Decision states the rule it sets in its own words and links pages of the site only, never a repository file ([CONSTITUTION.md](CONSTITUTION.md#adr-template)). A container's first such record also needs the page: `specification/decisions/<container>.md`, kind `adr`, and its path added to the three lists of ADR pages in `templates/macros.html` (in `home`, and in `linkers` for the kinds `adr` and `any`) |
| threat (a record) | the first record of `specification/security/threats.md` | Name the boundary and the elements; with no control, `status = "accepted-gap"` and a line on `specification/security/known-gaps.md` |
| control (a record) | the first record of `specification/security/controls.md` | List the threats it mitigates (1+) and the components that implement it in `elements` (1+) |
| concept | `concepts/overview.md` | Kind `concept`; the sections of [CONSTITUTION.md](CONSTITUTION.md#writing), no Takeaways callout |
| task | `tasks/run-a-project.md` | Kind `task`; Before you begin, one `##` per step with a numbered list, then What's next |
| tutorial | `tutorials/first-run.md` | Kind `tutorial`; Objectives, Before you begin, one `##` per lesson, then What's next |
| reference | `reference/report-directory.md` | Kind `reference`; tables first, one `##` per item |

A new sub-section needs its `_index.md` in one of the two shapes of [The theme](#the-theme), with `template = "docs.html"` and no `page_template`. A new collection needs three things: its top-level directory with a cards `_index.md` (`page_template = "doc-page.html"` included), its table in `config.toml` (`[extra.devlab.collections.<id>]` with `section = "<id>/_index.md"`, `<id>` the directory's name) and its link in the navigation (`{ collection = "<id>" }` in `links` of `[extra.devlab.navigation]`, at its place in the top bar). A new ID scheme also needs a branch in the `home` component of `templates/macros.html`, which maps an ID to the file that holds it, and its entries in `SCHEMES` and `RECORD_PAGES` of `scripts/check.py` (an element prefix: `ELEMENT_ID`, `ELEMENT_FILES`, the page that defines it, and `ELEMENT_TEXT`, which finds an element ID typed in prose; a link key: `LINK_KEYS` and `LINK_PREFIX`). A new element prefix is also added to the `<view>` list of the Element row of the ID table in [Content](#content).

## Diagrams

`diagrams/model.puml` defines every C4 element once, as one procedure per element (`!procedure $ctr_cli()` wrapping `Container(ctr_cli, …)`); the alias is the element ID with dots as underscores. The model is by role: an element is what a system or container does for Sauron, and the products that play the role are its technology label (the Git Repository Server is GitHub or GitLab). A foreign system is one element and every view draws it whole: the model holds no container of a foreign system, and the roles a system provides (the Git repository and the built-in CI Workflow Engine of the Git Repository Server; the container registry, the npm registry, the Maven registry and the file server of Artifactory) are words in the table below the diagram of Architecture > Containers, never elements. `style.puml` holds the shared skinparams, the trust boundary's tag and the fill of the foreign systems (`external_system`), darker than C4-PlantUML's so that its white text has a contrast of 4.5 to 1 or more. A C4 view includes both, calls the elements it shows, writes its own `Rel` lines and draws its legend inside the diagram (`SHOW_LEGEND()`); a sequence view draws none. Two views are plain PlantUML and include neither, because what they draw is no element of the architecture: `concepts` (the concepts) and `state-drain` (a state diagram of a run's states).

| View | Shows | Page |
|---|---|---|
| `c1-context` | Sauron and the people and systems around it | Architecture > System context |
| `c2-containers` | Sauron opened into its five containers, inside its boundary, with the operator and the three foreign systems the CLI reaches (the Git Repository Server, the CI Workflow Engine, Artifactory), each drawn whole | Architecture > Containers |
| `c2-sauron-cli`, `c2-sauron-plugin` | one container Sauron owns and what it relates to | the container's page under Architecture (Sauron CLI, Sauron plugin) |
| `c2-web-app`, `c2-report-directory`, `c2-container-runtime` | one container Sauron owns and what it relates to | the container's section of Architecture > Containers |
| `c3-cli-run-pipeline`, `seq-run` | the components of a run and a run end to end | Sauron CLI > Running a project |
| `c3-cli-integration`, `seq-step` | the components of a step and one step | Sauron CLI > Executing a step |
| `c3-plugin-host`, `seq-plugin-start` | the components that host plugins; launch, settings, configure and close | Sauron CLI > Hosting plugins |
| `state-drain` | drain and cancel | Sauron CLI > Drain and cancel |
| `c3-plugin-sdk`, `seq-plugin-call` | the components of the SDK; one operation, from the matching step to the applied response | Sauron plugin > Serving a plugin call |
| `sec-trust-boundaries` | the five trust boundaries and what crosses each | Concepts > Threat model |
| `concepts` | the concepts the other pages use | Concepts > Units of test |

`make docs/diagrams` renders every `.puml` except `model.puml` and `style.puml` with `-tsvg -nometadata` into `static/diagrams/`, and the SVGs are committed beside their sources. A page shows a view with the `diagram` component, scaled to the column's width with its proportions kept, reduced or enlarged; "Open full size" opens the SVG itself, at its own size.

## Vocabulary

`make docs/vocabulary` builds `cli/bin/sauron`, then runs `sauron export vocabulary --format yaml` for each configuration in `vocabulary/` (`gitlab`, `github`) and each engine (`ci`, `argo`), into `data/vocabulary/<repository>-<engine>.yaml`: four vocabulary documents. The configurations hold no token and no plugin; what the command does is on the site's [Commands](https://raitonbl.github.io/sauron/reference/commands/#the-vocabulary), and the document's format on its [Vocabulary document](https://raitonbl.github.io/sauron/reference/vocabulary-document/). Nothing generated is committed, because the documents carry the commit hash.

Zola builds `content/reference/language.md` from the four documents: under each of its headings the page calls the `vocabulary` component (`templates/shortcodes/vocabulary.html`), which loads them with `load_data`, so `zola build` and `zola check` fail without them. A sentence is keyed by its keyword and text, and its part is the documents that hold it:

| `part` | Prints |
|---|---|
| `common` | the sentences in all four documents, grouped under Given, When, Then |
| `gitlab`, `github` | the sentences in both documents of that Git host and in none of the other |
| `gitlab-ci` | the sentences in the document of GitLab with its own CI and in no other |
| `ci`, `argo` | the sentences in both documents of that engine and in none of the other; `argo`, the last part, also prints a sentence held in any other combination, naming its documents, so none is dropped |
| `types`, `values` | one table each, of the placeholder types and of the dynamic values; a type or value not in all four names its documents |

Every value the component prints is escaped (the descriptions hold `{{ … }}` and `<alias>`). The site hosts no vocabulary page.

## Commands and configuration

`make docs/reference` builds `cli/bin/sauron`, then runs `sauron export commands --format yaml` and `sauron export configuration --format yaml` into `data/reference/commands.yaml` and `data/reference/configuration.yaml`. Neither export reads a configuration, so neither document holds a credential; what the two commands do is on the site's Commands page, under [`sauron export commands`](https://raitonbl.github.io/sauron/reference/commands/#sauron-export-commands) and [`sauron export configuration`](https://raitonbl.github.io/sauron/reference/commands/#sauron-export-configuration). Nothing generated is committed.

Zola builds `content/reference/commands.md` and `content/reference/configuration.md` from the two documents. The first calls the `commands` component once for the index of every command and once under each command's heading; the second calls the `configuration` component once, for the table of every key. Both components load their document with `load_data`, so `zola build` and `zola check` fail without it, and both escape every value they print. The text around each generated part, such as what a command needs and its examples, is written on the page.

## Workflow

1. Change pages, templates or views; render the diagrams after a `.puml` change and commit the SVGs with it.
2. `make docs/serve` to read the result, drafts included; `make docs/check` before committing.
3. CI: when `ci.yaml` calls `docs.yaml` is in the root README's [CI](../README.md#ci). Its jobs, `site` and `diagrams` in parallel: `site` (in the build image, which ships Zola, `make -C docs check build`, one Make call that compiles the CLI and generates the vocabulary and reference documents once for both, and on `main` uploads `docs/public` as the Pages artifact) and `diagrams` (in the pinned PlantUML image, `make docs/diagrams` with `PLANTUML` set to the image's own command, then `git status --porcelain docs/static/diagrams` must print nothing, so a stale or uncommitted SVG fails; an SVG with no `.puml` fails R9 of `check`). `.github/workflows/pages.yaml` deploys the artifact to the `github-pages` environment, on `main` only, one deployment at a time (concurrency group `pages`), which needs GitHub Pages enabled (see the top of this file): `ci.yaml` calls it after `docs.yaml` and the CLI's build, and `docs.yaml` calls it itself when run from the Actions tab with `deploy` ticked.
