# Sauron web app

The browser UI that `sauron` serves. It is a React app built by Bun into `cli/internal/console/server/ui/static`, which the CLI embeds. Its rules are in [CONSTITUTION.md](CONSTITUTION.md).

## Layout

| Path | What it holds |
|---|---|
| `package.json`, `bun.lock`, `bunfig.toml`, `tsconfig.json`, `biome.json` | exact-pinned dependencies; the test preload; compiler and linter settings |
| `Makefile` | the targets below; Bun pinned |
| `scripts/` | `bundle-check.ts`: `scanBundle`, the rules a built bundle must obey |
| `tests/` | `setup.ts` registers happy-dom for component tests; `bundle.test.ts` runs `scanBundle` over the built bundle |
| `dev/` | the dev server: a proxy to a running `sauron`, or a fixture API |
| `src/` | `index.html` (entry page), `main.tsx` (mount), `app.tsx` (route → page), `fonts.ts` (registers the fonts), `assets/` (the logo) |
| `src/api/` | the API's types, decoders, `fetch` client, `openProject` (fetch, then validate at the commit), the read of a project's feature files and event stream |
| `src/state/`, `src/lib/` | pure functions: reducers, formatters, routing, grouping |
| `src/hooks/` | the only code that touches `history`, `localStorage`, timers and the stream, and that reads from the client as a page renders |
| `src/components/`, `src/pages/` | function components that render what hooks hand them |
| `src/styles/` | `tokens.css` (the design tokens, colours for both themes), `base.css` (the type roles), `components.css` (the shared parts), then one file per group of pages: `home.css`, `project.css`, `parameters.css`, `wizard.css`, `execution.css`, `vocabulary.css` |

## Architecture

Three layers, each testable without the one above:

1. `src/api` holds the API's types, the decoders that narrow `unknown` at the boundary, the `fetch` client and `watch`, which opens the event stream before the GET and drops the events the GET already holds.
2. `src/state` and `src/lib` hold pure functions: the event reducers, formatters, the router, the theme choice and link checks.
3. `src/pages` and `src/components` render what hooks hand them. `src/hooks` is the only code that touches `history`, `localStorage`, timers and `watch`, and that reads from the client as a page renders; an event handler may call the client and hand the answer to state.

`App` reads `GET /info` first and draws the loading page until it answers; then `AppShell` (header, navigation, theme toggle) draws the page of the current route.

### Routes

| Path | Page |
|---|---|
| `/` | home; `/?tag=<tag>` lists only the projects with that tag |
| `/add-project` | add a Git project |
| `/project/<name>` | a project, on its Executions tab |
| `/project/<name>/files`, `/parameters`, `/presets`, `/settings` | the project's other tabs |
| `/project/<name>/run` | new execution of the project |
| `/vocabulary` | vocabulary |
| `/vocabulary/types` | vocabulary types |
| `/configuration` | configuration |
| `/plugins` | plugins |
| `/execution/<id>` | execution live |
| `/execution/<id>/feature/<fid>` | feature |
| `/execution/<id>/scenario/<sid>` | scenario |
| `/execution/<id>/scenario/<sid>/logs` | logs |
| `/execution/<id>/scenario/<sid>/traces` | traces |

`src/lib/route.ts` turns a path, with its query, into a route and back; ids and project names are URL-encoded. Any other path is the not-found page. Links navigate with `history.pushState`, so the server only answers `index.html` for a deep link.

### Pages

Each page has its file in `src/pages/`, named after it, with its cards and dialogs beside it (a project's tabs and the new execution's steps one file each, `project-<tab>.tsx` and `new-execution-<step>.tsx`); the endpoints are in the web API's contract, [`cli/api/web/v1/openapi.yaml`](../cli/api/web/v1/openapi.yaml). Every page reads `/api/v1`; a live page holds its state through `watch`. What each page shows is on the documentation site, under [Web app](https://raitonbl.github.io/sauron/concepts/web-app/).

| Pages | Files in `src/pages/` |
|---|---|
| Home | `home.tsx`, with `project-table.tsx` and `home-running-row.tsx` |
| Add project | `add-project.tsx`, with `add-project-folders.tsx` (the tree) and `add-project-details.tsx` (the side card) |
| A project | `project.tsx`; its tabs `project-executions.tsx`, `project-files.tsx` (with `fetched-ago.tsx`), `project-parameters.tsx`, `project-presets.tsx` (with `preset-item.tsx`, `preset-dialog.tsx` and `remove-preset-dialog.tsx`) and `project-settings.tsx`; `remove-execution-dialog.tsx` |
| New execution | `new-execution.tsx`; its steps `new-execution-scope.tsx` (with `retry-dropped.tsx`), `new-execution-parameters.tsx` (with `new-execution-parameter-input.tsx`, `new-execution-presets.tsx` and `preset-view.tsx`) and `new-execution-confirm.tsx` |
| An execution | `execution-live.tsx`, with `execution-overview.tsx`, `execution-error.tsx`, `execution-remove-dialog.tsx`, `execution-removed.tsx`, `running-card.tsx` and `feature-card.tsx` |
| A feature | `feature.tsx`, with `scenario-row.tsx`, `scenario-progress.tsx` and `scenario-squares.tsx` |
| A scenario, its logs and traces | `scenario.tsx`, `logs.tsx` and `traces.tsx`, in `scenario-frame.tsx`; `scenario-body.tsx`, `step-timeline.tsx`, `log-view.tsx`, `trace-view.tsx` and `trace-row.tsx` |
| Vocabulary | `vocabulary.tsx` and `vocabulary-types.tsx`, in `vocabulary-frame.tsx`; `vocabulary-sentence.tsx` |
| Configuration, plugins | `configuration.tsx` with `configuration-card.tsx`; `plugins.tsx` with `plugin-card.tsx` |
| Shared by pages | `stop-dialog.tsx`, `report-dialog.tsx`, `project-file-viewer.tsx`, `problem-list.tsx`, `loading.tsx`, `not-found.tsx` |

- The new execution page keeps its choices in `src/state/wizard.ts`, a reducer over its steps, and what the validation says of the chosen files in `src/state/files.ts`; `src/lib/parameter-schema.ts` checks a parameter's value against its schema, in the server's words, and `src/lib/gherkin.ts` highlights a feature file. `useLeaveGuard` (`src/hooks/use-route.ts`) holds a reload, a closed tab or an in-app link while a page holds a choice.
- `src/lib/configuration.ts` groups the configuration's keys into sections by prefix and puts any key it does not know under "Other", so no entry is hidden.

### Look

The tokens of `src/styles/tokens.css` are the colours, one dark and one light value per token, and the sizes both themes share: the type scale, the spacing, the radii, and the heights and widths of a control, an icon button, the top bar, a dialog and the side panel. `<html data-theme>` selects the theme: the first visit follows `prefers-color-scheme`, then the toggle's choice is kept in `localStorage` under `sauron.theme`.

The parts every page shares are components of `src/components/`, styled in `components.css`: `Button`, `IconButton`, `StateBadge`, `TagList`, `Modal`, `SidePanel`, `Banner`, `EmptyState`, `Tabs`, `Counters`, `Pager`, `DataTable` and `Field`. A page's own layout goes in its group's style file.

`src/fonts.ts` loads Space Grotesk 500 and 700, Inter 400, 500, 600 and 700 and JetBrains Mono 400 and 700; Inter 700 is the weight of a status pill and of the primary button.

## Tests

Tests sit beside the file they test (`x.ts` ⇒ `x.test.ts`) and run with `bun test`:

- `make webapp/test` runs the unit tests (`src/api`, `src/state`, `src/lib`, `dev/`, `scripts/`) and the component tests (`src/components`, `src/pages`, `src/app.test.tsx`), which render into happy-dom (registered by `tests/setup.ts`). Page tests read the golden fixtures, through a stub client or the real client over a fake `fetch`.
- `make webapp/build` runs `tests/bundle.test.ts` after the build: `scanBundle` over the built bundle.

## Commands

Run them from the repo root (the root `Makefile` delegates to `webapp/Makefile`). Each target that runs Bun refuses a Bun other than `BUN_VERSION`, and `sbom` and `scan` refuse a trivy other than `TRIVY_VERSION` (both in `webapp/Makefile`).

```sh
make webapp/install    # bun install --frozen-lockfile
make webapp/build      # the bundle into cli/internal/console/server/ui/static, the licences, then tests/bundle.test.ts
make webapp/lint       # src/api/openapi.ts up to date, tsc --noEmit, then biome ci
make webapp/test       # bun test src dev scripts
make webapp/dev        # the dev server, proxying /api to a running sauron
make webapp/fixtures   # the dev server, answering /api from the golden fixtures
make webapp/preview    # build, then serve the bundle with the golden fixtures
make webapp/sbom       # CycloneDX SBOM of the packages the bundle ships, read from bun.lock, in webapp/sbom/
make webapp/scan       # that SBOM scanned by trivy; fails on a HIGH or CRITICAL vulnerability
```

## Developing

The dev server (`dev/server.ts`) listens on `http://127.0.0.1:3000`. It serves the app from `src/index.html` with Bun's development bundling, which reloads on change, and answers `/api/*` in one of three ways.

### Against a running sauron

```sh
make webapp/dev                                   # the sauron on http://127.0.0.1:7878
make webapp/dev SAURON_URL='http://127.0.0.1:7879/' # one on another port
```

The server forwards every `/api` request to that sauron with the same method, path, query and body, and rewrites `Host` and `Origin` to sauron's, because sauron accepts only its own. Answers stream back as they arrive, so the event stream flows.

### Against the golden fixtures

```sh
make webapp/fixtures
```

`dev/fixtures.ts` answers every `/api/v1` request from `cli/internal/console/server/rest/testdata/golden/`:

- Every GET answers its fixture with `X-Event-Id: 01JE0000000000000000000000`, which is below every event fixture's id. Lists honour `offset`, `limit`, `state` (executions and scenarios) and `featureId` (scenarios), and answer `X-Total-Count` (the items that match) and `X-Result-Count` (the items in the page).
- `GET …/scenario/{sid}` answers `scenario-failed.json` when `sid` is that fixture's id, and `scenario.json` for any other id.
- `GET /vocabulary` with `Accept: application/yaml` answers the same document as YAML.
- `GET /project` answers `project-list.json`, `GET /project/{name}` and `PATCH` answer `project.json`, `DELETE` answers 204, `POST /project` answers 201 `project.json` with a `Location` (409 `PROJECT_NAME_TAKEN` when the name is `taken`), `POST /project/{name}/fetch` answers `project-fetch.json` `GET /project/{name}/parameter` answers `project-parameter-list.json` `GET /project/{name}/type` answers `project-type-list.json`, `GET /project/{name}/preset` answers `project-preset-list.json`, `POST` answers 201 `project-preset.json` with a `Location`, `PATCH /project/{name}/preset/{preset}` answers `project-preset.json` and `DELETE` answers 204.
- `GET /project/{name}/file` answers `project-file.txt` as text, 400 `INVALID_REQUEST` when the path is neither a feature file nor an index, values or `<name>.preset.yaml|json` file, and 413 `FILE_TOO_LARGE` when it contains `large`.
- `POST /repository/tree` answers `repository-tree.json`, and 400 `GIT_FAILED` when the URI contains `missing`.
- `POST /validation` answers `validation-invalid.json` when the project contains `invalid`, 400 `PATH_NOT_FOUND` when it contains `missing`, and `validation-ok.json` for any other.
- An id `unknown` anywhere in the path answers 404 `NOT_FOUND`.
- `GET /event` sends one event fixture every second, in id order: scenario events only with `executionId`, `ExecutionAttributeValueChangeEvent` only without it, and never `StreamResetEvent`. A `: keep-alive` comment follows every 15 seconds.

### The built bundle under the server's policy

```sh
make webapp/preview
```

This builds the bundle, then serves `cli/internal/console/server/ui/static` with the fixtures. A path that is no file answers `index.html`, as sauron does for client routes. Every answer carries `Content-Security-Policy: default-src 'self'`, so a font, script or style the policy would block fails here too.

## The bundle

`make webapp/build` runs:

```sh
bun build ./src/index.html --production --public-path / --sourcemap=none --outdir ../cli/internal/console/server/ui/static
```

- `--production` minifies and sets `NODE_ENV=production`; without it the bundle is React's development build.
- `--public-path /` makes every asset URL absolute. The server answers `index.html` for client routes such as `/execution/<id>/…`, where a relative URL would not resolve.
- `--sourcemap=none`: no source maps ship.

Asset names carry a hash (`<name>-<hash>.<ext>`), so every file but `index.html` can be cached for ever. The build first empties `cli/internal/console/server/ui/static` but keeps its `.gitkeep`.

Fonts (Space Grotesk, Inter, JetBrains Mono; `latin` and `latin-ext`; woff2) are imported from `src/fonts.ts` and registered with the `FontFace` API. A CSS `@font-face url()` would be inlined by Bun as a `data:` URL, which the server's content security policy (`default-src 'self'`) blocks.

The licences of the runtime packages (the three font families, `react`, `react-dom`, `scheduler`) are copied into the bundle's `licenses/`. `tests/bundle.test.ts` then checks the bundle: no outside URL, no source map, hashed assets, absolute asset URLs, no inline script or style, no `data:` URL, no unexpected file, every licence present.

## The API contract

`src/api/openapi.ts` is generated from the web API's contract, `cli/api/web/v1/openapi.yaml`, by `bun run openapi` (openapi-typescript, which runs on TypeScript 5's compiler API through the `typescript5` alias, since TypeScript 7 has none); never edit it by hand. `make webapp/lint` fails when it is stale. `src/api/types.ts` gives its schemas the names the app uses; only the setting entry, whose value the contract leaves untyped, and the vocabulary document, which the contract takes from the vocabulary schema, stay written by hand. Every response passes a decoder of `src/api/decoders.ts` before the app reads it: a decoder narrows `unknown` into its type, drops keys the type does not name, and throws a `DecodeError` naming the path of a bad value (`execution.scenarioCount.PASSED: expected number`).

The golden fixtures, one JSON body per shape, per event type and per error code, live in `cli/internal/console/server/rest/testdata/golden/`. `configuration.json` and `vocabulary.json` are written from the real use case output by the CLI's usecase tests (with `-update`); the rest are hand-written. `TestFixturesDecode` decodes every one and expects it back unchanged, so a key the types do not know fails it: it is the drift alarm between the server and the UI. `TestEveryFixtureIsCovered` fails when a fixture file has no row in its table.

## CI

`.github/workflows/webapp.yaml` (when it runs: the root [CI](../README.md#ci)); it also runs on its own from the Actions tab. It has four jobs, each one Make target, in two stages: the check stage runs `lint`, `test` and `scan` in parallel, and the build stage runs `build` once all three pass. Every job that runs Bun installs with the lockfile frozen, so a `bun.lock` that does not match `package.json` fails it. Each job that runs Bun installs the version `make -s print-BUN_VERSION` prints; `scan` installs only trivy. `build` runs `make webapp/build`, whose `tests/bundle.test.ts` owns the rules the bundle must obey, and uploads the bundle as `webapp-bundle`. `scan` reads the SBOM `make webapp/sbom` writes from `bun.lock`, which leaves out dev dependencies and needs no install, and fails on a HIGH or CRITICAL vulnerability; the SBOM is kept as `webapp-sbom` either way. Exceptions to the gate are the root `.trivyignore.yaml`'s.
