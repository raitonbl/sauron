# Sauron documentation site

`docs/` is a [Zola](https://www.getzola.org/) website and Sauron's product specification: its requirements, features, C4 architecture, decisions, threat model, and how to use and extend it, told as one story for seven audiences. Its address is <https://delfimarime.github.io/sauron>, where the `deploy` job publishes it from `main` once GitHub Pages is enabled in the repository settings (source: GitHub Actions); until then that address serves nothing. The rules every page follows are in [CONSTITUTION.md](CONSTITUTION.md); the vocabulary the pages use is the root README's [Glossary](../README.md#glossary).

## Layout

```
docs/
├── config.toml           base_url, taxonomies, search, link checker, [extra] repository and product_version
├── Makefile              the docs/* targets (see Commands)
├── themes/book/          the Book theme, vendored with its LICENSE and one patched line (see Pinned versions)
├── templates/            overrides of Book: index.html (the shell), landing.html, page.html, section.html;
│                         Tera components: macros.html (the templates'), shortcodes/{ref,deep,callout,takeaways,diagram}.html (content's)
├── sass/site.scss        additions to Book's styles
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
make docs/build        # the site into docs/public/
make docs/serve        # the site on a local server, rebuilt on each change
make docs/check        # check_test.py, then check.py (rules R1 to R11), then zola check
make docs/diagrams     # every view in diagrams/ to static/diagrams/<view>.svg (needs Docker)
make docs/vocabulary   # builds the CLI, then the four vocabulary pages and documents
```

`build`, `serve` and `check` refuse any Zola but the pinned one. `ZOLA` names the binary when the pinned one is not `zola` on the `PATH`: `make docs/build ZOLA=/path/to/zola-0.23.6`.

`python3 docs/scripts/check.py` takes `--only R4,R7` (those rules only), `--list-ids` (every defined ID, one per line) and `--complete` (adds R2's clause that each ID scheme is numbered from 1 without a gap, which `make docs/check` leaves out while the catalogues are being written). The checker's tests run alone from `docs/`: `python3 -m unittest scripts/check_test.py`.

## Pinned versions

| Tool | Pin | Used by |
|---|---|---|
| Zola | `0.23.6` (`ZOLA_VERSION` in `docs/Makefile`, and `zola@…` in the `check` and `build` jobs of `.github/workflows/docs.yaml`) | `build`, `serve`, `check` |
| Book theme | `getzola/book` at `4d4c44d8fe36b6ed66844981b774a65260acb960`, vendored in `themes/book/` with one patched line: in `templates/index.html` line 66, `subsection.pages \| filter(attribute="path", value=current_path)` is `[p for p in subsection.pages if p.path == current_path]`, because Zola 0.23's Tera 2 has no `filter` filter and Book at that commit does not compile without the change | every page |
| PlantUML | `plantuml/plantuml:1.2026.10@sha256:2cf2f097652701319e29b9e6a809e68d4ddb06fbeeb696705c097da8fa6d0507` (`PLANTUML_IMAGE` in `docs/Makefile`) | `diagrams`: one image renders the same bytes on every machine |
| C4-PlantUML | `2.14.0`, the standard library bundled in that image (each view's `!include <C4/…>`) | every view |
| Python | 3.11 or later, standard library only (`tomllib`) | `check` |

The actions in `.github/workflows/docs.yaml` are pinned by SHA there.

## Content

```
content/
├── _index.md        the landing page
├── paths/           one reading path per audience
├── story/           the eight-step tour, 01 to 08
├── product/         vision, problem, personas, scope, concepts
├── requirements/    functional/req-f-NNN.md, quality/nfr-<q>-NNN.md
├── features/        feat-NN.md
├── architecture/    context.md, containers.md, crosscutting.md, components/, runtime/
├── decisions/       adr/adr-NNNN.md, code/dec-NNN.md
├── security/        the security pages, threats/thr-NNN.md, controls/ctl-NNN.md
├── use/             guides for operators
├── extend/          guides for plugin authors
├── quality/         tests, CI and engineering rules
└── project/         status, roadmap, contributing
```

Only the section indexes and the exemplars of [Adding a page](#adding-a-page) exist so far; the other files are the target layout.

A record's file name is its ID in lower case, so an ID gives its file: `ADR-0011` is `decisions/adr/adr-0011.md`.

| ID | Scheme | File |
|---|---|---|
| Functional requirement | `REQ-F-NNN` | `requirements/functional/req-f-NNN.md` |
| Quality requirement | `NFR-<q>-NNN`, `<q>` one of `SEC` `OBS` `REL` `PRF` `PRT` `USE` `MNT` `SUP` | `requirements/quality/nfr-<q>-NNN.md` |
| Feature | `FEAT-NN` | `features/feat-NN.md` |
| ADR | `ADR-NNNN` | `decisions/adr/adr-NNNN.md` |
| Code decision | `DEC-NNN` | `decisions/code/dec-NNN.md` |
| Threat | `THR-NNN` | `security/threats/thr-NNN.md` |
| Control | `CTL-NNN` | `security/controls/ctl-NNN.md` |
| Element | `ctx.<name>`, `ctr.<name>`, `cmp.<view>.<name>` with `<view>` one of `run` `int` `host` `sdk`; characters `[a-z0-9.]`, so a multi-word name is joined without a separator (`ctx.pluginauthor`, alias `ctx_pluginauthor`) | the view at its level: `architecture/context.md`, `architecture/containers.md`, `architecture/components/{cli-run-pipeline,cli-integration,plugin-host,plugin-sdk}.md` |

The sidebar follows the sections and pages in `weight` order, and every section sorts its pages by weight (`sort_by = "weight"`), so prev/next follows weight too. A section with `extra.menu = "index-only"` (functional, quality, adr, code, threats, controls) lists no children in the sidebar; its index lists them.

## Front matter

Every page and section has `title` (on one line), `description` (the lead, rendered large, 20 to 240 characters), `weight`, and:

```toml
[extra]
kind     = "narrative"   # narrative | requirement | feature | view | adr | decision | threat | control
audience = ["operator"]  # 1+ of: non-technical product-manager product-owner operator developer plugin-author security
level    = "detail"      # overview | detail | reference
```

| Kind | `[extra]` adds | `[taxonomies]`: the links written on this page |
|---|---|---|
| requirement | `id`, `area`, `priority` (must, should, could, unset), `status` (proposed, accepted, implemented, verified, withdrawn), `verified_by`, `origin` (reverse-engineered, spec), `reviewed` | none |
| feature | `id`, `theme`, `status` (planned, partial, delivered); `slug` at the top level gives the URL | `requirements` (1+), `elements` (1+) |
| view | `view` (c1, c2, c3, sequence, state, dfd), `diagram`; for c1 to c3, `[[extra.elements]]` tables with `id`, `name`, `type`, `technology`, `does`, `source` | none |
| adr | `id`, `status` (proposed, accepted, deprecated, superseded), `date`, `dated_by` (commit, writing), `supersedes`, `rules`, `reviewed` | `requirements`, `elements` (1+) |
| decision | `id`, `status` (accepted, deprecated, superseded), `enforced_by`, `rule` | `adrs`, `elements` |
| threat | `id`, `boundary` (TB-1 to TB-5), `stride` (S, T, R, I, D, E), `likelihood` and `impact` (low, medium, high), `status` (mitigated, partially-mitigated, accepted-gap) | `elements` (1+) |
| control | `id`, `status` (implemented, partial, planned), `implemented_in`, `verified_by` | `threats` (1+), `requirements`, `elements` |

- `rules`, `rule`, `implemented_in` and an element's `source` hold repository-relative paths, optionally with an anchor (`cli/README.md#report-directory`); the templates render them as `<repository>/blob/main/<path>`.
- A section `_index.md` is kind `narrative`, level `reference`, and adds `sort_by`, `extra.listing` (`requirements`, `features`, `records`, `threats` or `pages`: what its index lists) and, for the six sections above, `extra.menu`. The root `_index.md` sets `template = "landing.html"`.
- The taxonomies (`requirements`, `elements`, `adrs`, `threats`) render no page; the templates read them to generate the other side of each link: "Delivered by", "Decided in", "Refined by" and "Controls" on the target, and "Linked from" in a view's element table.
- The trust boundaries: TB-1 the operator's host and inputs into the `sauron` process; TB-2 `sauron` and a plugin process; TB-3 `sauron` and the Git hosts and engines; TB-4 `sauron` and downloaded content; TB-5 `sauron` and its outputs.
- `product_version` in `config.toml` is shown in every footer and must equal `version` in [cli/package.json](../cli/package.json), because Zola cannot read a file outside the site; `check.py` (R10) fails when they differ.

## Components in content

Zola 0.23 has no shortcodes: a page calls the Tera components of `templates/shortcodes/`.

| Call | Renders |
|---|---|
| `{{ <ref id="ADR-0011" /> }}` | The ID linked to its page, with its title (an element's name); an unknown ID fails the build |
| `{% <deep title="For engineers"> %}…{% </deep> %}` | A collapsed block |
| `{% <callout kind="inferred"> %}…{% </callout> %}` | An aside; `kind` is one of `note`, `warning`, `security`, `decision`, `inferred`; another fails the build |
| `{% <takeaways> %}…{% </takeaways> %}` | At most three bullets; a fourth fails the build |
| `{{ <diagram src="c1-context" alt="…" /> }}` | `static/diagrams/<src>.svg` inlined, with an "Open full size" link |

## Adding a page

Copy the exemplar of its kind, give it the next free ID of its scheme, and run `make docs/check`.

| Kind | Exemplar | Then |
|---|---|---|
| requirement | `requirements/functional/req-f-001.md`, `requirements/quality/nfr-sec-001.md` | Name the proving test in `verified_by`; a new requirement is `reviewed = false` until the user reviews it. Link a `REQ-F` from a feature (from none only while it is `proposed` or `withdrawn`) and an `NFR` from a feature, control or ADR, never from itself |
| feature | `features/feat-13.md` | Set `slug`; list the requirements it satisfies and the elements that realise it |
| view | `architecture/context.md` | Add the `.puml` view and render it (see Diagrams); define the elements at that level in `[[extra.elements]]` |
| adr | `decisions/adr/adr-0011.md` | Date it from the introducing commit (`git log --reverse --date=short --format='%ad' -S'<symbol>' -- <path> \| head -1`, `dated_by = "commit"`), otherwise the writing date (`dated_by = "writing"`) |
| decision | `decisions/code/dec-019.md` | Name the ADRs it refines and the rule it applies |
| threat | `security/threats/thr-001.md` | Name the boundary and the elements; with no control, `status = "accepted-gap"` and a line on `security/known-gaps.md` |
| control | `security/controls/ctl-001.md` | List the threats it mitigates (1+); with status `implemented` or `partial`, name the code in `implemented_in` |
| narrative | `story/04-*.md` | Kind `narrative`; a takeaways block unless the level is `reference` |

A new section needs its `_index.md`; a new ID scheme also needs a branch in the `path` component of `templates/macros.html`, which maps an ID to its file, and its entry in `SCHEMES` of `scripts/check.py` (an element prefix: `ELEMENT_ID` and `ELEMENT_FILES`; a taxonomy value: `TAXONOMY_PREFIX`).

## Diagrams

`diagrams/model.puml` defines every C4 element once, as one procedure per element (`!procedure $ctr_cli()` wrapping `Container(ctr_cli, …)`); the alias is the element ID with dots as underscores. `style.puml` holds the shared skinparams, legend and boundary tags. A view (`c1-context.puml`, …) includes both, calls the elements it shows and writes its own `Rel` lines. `make docs/diagrams` renders every `.puml` except `model.puml` and `style.puml` with `-tsvg -nometadata` into `static/diagrams/`, and the SVGs are committed beside their sources. A page shows a view with the `diagram` component.

## Vocabulary

`make docs/vocabulary` builds `cli/bin/sauron`, then runs `sauron vocabulary` for each configuration in `vocabulary/` (`gitlab`, `github`) and each engine (`ci`, `argo`): `--format html` into `static/vocabulary/<repository>-<engine>/index.html` and `--format yaml` into `data/vocabulary/<repository>-<engine>.yaml`. The configurations hold no token and no plugin; what the command does is in [cli/README.md](../cli/README.md#the-vocabulary). `content/use/vocabulary.md` links the four pages. Nothing generated is committed, because the documents carry the commit hash.

## Workflow

1. Change pages, templates or views; render the diagrams after a `.puml` change and commit the SVGs with it.
2. `make docs/serve` to read the result, `make docs/check` before committing.
3. CI: when `ci.yaml` calls `docs.yaml` is in the root README's [CI](../README.md#ci). Its jobs: `check` (`make docs/check`), `diagrams` (`make docs/diagrams`, then `git status --porcelain docs/static/diagrams` must print nothing, so a stale or uncommitted SVG fails; an SVG with no `.puml` fails R9 of `check`), `build` (`make docs/vocabulary docs/build`, uploaded as the Pages artifact) and, on `main` only, `deploy` to the `github-pages` environment, one deployment at a time (concurrency group `pages`). The deploy fails until GitHub Pages is enabled in the repository settings with GitHub Actions as its source, which is the repository owner's step.
