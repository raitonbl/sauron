# Sauron web app

The browser UI that `sauron` serves. It is a React app built by Bun into `cli/internal/console/web/app/static`, which the CLI embeds. Its rules are in [CONSTITUTION.md](CONSTITUTION.md).

## Layout

| Path | What it holds |
|---|---|
| `package.json`, `bun.lock`, `bunfig.toml`, `tsconfig.json`, `biome.json` | exact-pinned dependencies; the test preload; compiler and linter settings |
| `Makefile` | the targets below; Bun pinned |
| `scripts/` | `bundle-check.ts`: `scanBundle`, the rules a built bundle must obey |
| `tests/` | `setup.ts` registers happy-dom for component tests; `bundle.test.ts` runs `scanBundle` over the real `dist/` |
| `dev/` | the dev server: a proxy to a running `sauron`, or a fixture API |
| `src/` | `index.html` (entry page), `main.tsx` (mount), `app.tsx` (route → page), `fonts.ts` (registers the fonts), `assets/` (the logo) |
| `src/api/` | the API's types, decoders, `fetch` client and event stream |
| `src/state/`, `src/lib/` | pure functions: reducers, formatters, routing, grouping |
| `src/hooks/` | the only code that touches `history`, `localStorage`, timers, the stream and the client |
| `src/components/`, `src/pages/` | function components that render what hooks hand them |
| `src/styles/` | colour tokens for both themes, base styles, components, page layouts |

## Architecture

Three layers, each testable without the one above:

1. `src/api` holds the API's types, the decoders that narrow `unknown` at the boundary, the `fetch` client and `watch`, which opens the event stream before the GET and drops the events the GET already holds.
2. `src/state` and `src/lib` hold pure functions: the event reducers, formatters, the router, the theme choice and link checks.
3. `src/pages` and `src/components` render what hooks hand them. `src/hooks` is the only code that touches `history`, `localStorage`, timers, `watch` and the client.

`App` reads `GET /info` first. While it loads, the Loading page shows; a failure shows "Sauron is not answering." with Retry. Once it answers, `AppShell` (header, navigation, theme toggle) draws the page of the current route.

### Routes

| Path | Page |
|---|---|
| `/` | home; `/?tag=<tag>` lists only the executions with that tag |
| `/new` | new execution |
| `/vocabulary` | vocabulary |
| `/vocabulary/types` | vocabulary types |
| `/configuration` | configuration |
| `/plugins` | plugins |
| `/execution/<id>` | execution live |
| `/execution/<id>/feature/<fid>` | feature |
| `/execution/<id>/scenario/<sid>` | scenario |
| `/execution/<id>/scenario/<sid>/logs` | logs |
| `/execution/<id>/scenario/<sid>/traces` | traces |

`src/lib/route.ts` turns a path, with its query, into a route and back; ids are URL-encoded. Any other path is the not-found page. Links navigate with `history.pushState`, so the server only answers `index.html` for a deep link.

### Pages

Every page reads `/api/v1`. "Live" means the page holds its state through `watch`: it opens the event stream, then the GETs, and applies the events after them.

| Page | File | Endpoints |
|---|---|---|
| loading | `src/pages/loading.tsx` (drawn by `src/app.tsx`) | `GET /info` |
| home | `src/pages/home.tsx` (one card: `execution-card.tsx`) | live: `GET /event`, `GET /execution`; `DELETE /execution/{id}` |
| stop dialog | `src/pages/stop-dialog.tsx` | `PATCH /execution/{id}` (`CANCELLING`) |
| new execution | `src/pages/new-execution.tsx` (steps: `new-execution-collection.tsx`, `new-execution-files.tsx`, `new-execution-parameters.tsx`, `new-execution-confirm.tsx`) | `GET /execution`, `GET /collection`, `POST /validation`, `GET /collection/{name}/file?path=<p>`, `GET /collection/{name}/parameter`, `POST /execution` |
| execution live | `src/pages/execution-live.tsx` | live: `GET /event?executionId=<id>`, `GET /execution/{id}`, `GET /execution/{id}/feature`, `GET /execution/{id}/scenario`; `PATCH /execution/{id}` |
| feature | `src/pages/feature.tsx` | as execution live |
| scenario | `src/pages/scenario.tsx` | as execution live, plus `GET /execution/{id}/scenario/{sid}` |
| logs | `src/pages/logs.tsx` | as scenario, plus `GET /execution/{id}/scenario/{sid}/log?offset=<n>&limit=1000` every 2 s while the scenario is `PENDING` or `RUNNING`, then once more |
| traces | `src/pages/traces.tsx` | as scenario, plus `GET /execution/{id}/scenario/{sid}/trace` every 5 s under the same condition |
| vocabulary | `src/pages/vocabulary.tsx` (header and tabs: `vocabulary-frame.tsx`) | `GET /vocabulary` (JSON; the downloads ask `Accept: application/json` or `application/yaml`) |
| vocabulary types | `src/pages/vocabulary-types.tsx` | as vocabulary |
| configuration | `src/pages/configuration.tsx` | `GET /configuration`; the concurrency row comes from `GET /info` |
| plugins | `src/pages/plugins.tsx` (one card: `plugin-card.tsx`) | `GET /plugin` |
| not found | `src/pages/not-found.tsx` | none |

The new execution page keeps its choices in `src/state/wizard.ts`, a reducer over four steps: Collection (name, tags, description, the collection), Files (the validation, which lists the parameters file beside the feature files, and a file's text, a feature file's with Gherkin highlighting from `src/lib/gherkin.ts`), Parameters (one value for each parameter the collection uses, its input, default, hint and placeholder taken from its schema, checked on leaving the input and on Next by `src/lib/parameter-schema.ts` in the server's words, and the maximum concurrency) and Confirm. The name follows the collection's until it is edited, with " 2", " 3"… when Home lists that name already. A typed tag is added on Enter, a comma, leaving the input or Next, by the same rules. A refused field goes back to its step, and focus goes to the first field in error, or to the step's heading when the step changes; a refused parameter the scan did not list makes the page scan again, and one still missing is told as the step's error. A problem in Files opens its file at its marked line. A create answered after the user left is dropped. While the page holds a choice, `useLeaveGuard` (`src/hooks/use-route.ts`) holds a reload or a closed tab with the browser's question and an in-app link with a dialog. Each tag on Home's cards and the live header links to Home filtered by it (`withTag`, `src/state/home.ts`).

`src/lib/configuration.ts` groups the configuration into sections by key prefix (repository, engine, scenarios, commands, package registries) and puts any key it does not know under "Other", so no entry is hidden. A sensitive entry or plugin setting is drawn `****` by `MaskedValue`.

### Look

The tokens of `src/styles/tokens.css` are the colours, one dark and one light value per token. `<html data-theme>` selects the theme: the first visit follows `prefers-color-scheme`, then the toggle's choice is kept in `localStorage` under `sauron.theme`.

## Tests

Tests sit beside the file they test (`x.ts` ⇒ `x.test.ts`) and run with `bun test`:

- `make webapp/test` runs the unit tests (`src/api`, `src/state`, `src/lib`, `dev/`, `scripts/`) and the component tests (`src/components`, `src/pages`, `src/app.test.tsx`), which render into happy-dom (registered by `tests/setup.ts`). Page tests read the golden fixtures, through a stub client or the real client over a fake `fetch`.
- `make webapp/build` runs `tests/bundle.test.ts` after the build: `scanBundle` over the real `dist/`.

## Commands

Run them from the repo root (the root `Makefile` delegates to `webapp/Makefile`). Each target that runs Bun refuses a Bun other than 1.4.5, and `sbom` and `scan` refuse a trivy other than 0.76.2.

```sh
make webapp/install    # bun install --frozen-lockfile
make webapp/build      # the bundle into cli/internal/console/web/app/static, the licences, then tests/bundle.test.ts
make webapp/lint       # src/api/openapi.ts up to date, tsc --noEmit, then biome ci
make webapp/test       # bun test src dev scripts
make webapp/dev        # the dev server, proxying /api to a running sauron
make webapp/fixtures   # the dev server, answering /api from the golden fixtures
make webapp/preview    # build, then serve dist/ with the golden fixtures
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

`dev/fixtures.ts` answers every `/api/v1` request from `cli/internal/console/web/rest/testdata/golden/`:

- Every GET answers its fixture with `X-Event-Id: 01JE0000000000000000000000`, which is below every event fixture's id. Lists honour `offset`, `limit`, `state` (executions and scenarios) and `featureId` (scenarios), and answer `X-Total-Count` (the items that match) and `X-Result-Count` (the items in the page).
- `GET …/scenario/{sid}` answers `scenario-failed.json` when `sid` is that fixture's id, and `scenario.json` for any other id.
- `GET /vocabulary` with `Accept: application/yaml` answers the same document as YAML.
- `GET /collection/{name}/file` answers `collection-file.txt` as text, 400 `INVALID_REQUEST` when the path neither ends in `.feature` nor is `parameters.yaml` or `parameters.json`, and 413 `FILE_TOO_LARGE` when it contains `large`.
- `POST /validation` answers `validation-invalid.json` when the path contains `invalid`, 400 `PATH_NOT_FOUND` when it contains `missing`, and `validation-ok.json` for any other path.
- `POST /execution` answers 400 `INVALID_REQUEST` (three details) when the name is `taken`, and 201 `execution.json` with a `Location` otherwise.
- `PATCH /execution/{id}` answers `execution.json` with the state `CANCELLING`. `DELETE` answers 204.
- An id `unknown` anywhere in the path answers 404 `NOT_FOUND`.
- `GET /event` sends one event fixture every second, in id order: scenario events only with `executionId`, `ExecutionAttributeValueChangeEvent` only without it, and never `StreamResetEvent`. A `: keep-alive` comment follows every 15 seconds.

### The built bundle under the server's policy

```sh
make webapp/preview
```

This builds the bundle, then serves `cli/internal/console/web/app/static` with the fixtures. A path that is no file answers `index.html`, as sauron does for client routes. Every answer carries `Content-Security-Policy: default-src 'self'`, so a font, script or style the policy would block fails here too.

## The bundle

`make webapp/build` runs:

```sh
bun build ./src/index.html --production --public-path / --sourcemap=none --outdir ../cli/internal/console/web/app/static
```

- `--production` minifies and sets `NODE_ENV=production`; without it the bundle is React's development build.
- `--public-path /` makes every asset URL absolute. The server answers `index.html` for client routes such as `/execution/<id>/…`, where a relative URL would not resolve.
- `--sourcemap=none`: no source maps ship.

Asset names carry a hash (`<name>-<hash>.<ext>`), so every file but `index.html` can be cached for ever. The build first empties `dist/` but keeps its `.gitkeep`.

Fonts (Space Grotesk, Inter, JetBrains Mono; `latin` and `latin-ext`; woff2) are imported from `src/fonts.ts` and registered with the `FontFace` API. A CSS `@font-face url()` would be inlined by Bun as a `data:` URL, which the server's content security policy (`default-src 'self'`) blocks.

The licences of the runtime packages (the three font families, `react`, `react-dom`, `scheduler`) are copied into `dist/licenses/`. `tests/bundle.test.ts` then checks the bundle: no outside URL, no source map, hashed assets, absolute asset URLs, no inline script or style, no `data:` URL, no unexpected file, every licence present.

## The API contract

`src/api/openapi.ts` is generated from the web API's contract, `cli/api/web/v1/openapi.yaml`, by `bun run openapi` (openapi-typescript, which runs on TypeScript 5's compiler API through the `typescript5` alias, since TypeScript 7 has none); never edit it by hand. `make webapp/lint` fails when it is stale. `src/api/types.ts` gives its schemas the names the app uses; only the setting entry, whose value the contract leaves untyped, and the vocabulary document, which the contract takes from the vocabulary schema, stay written by hand. Every response passes a decoder of `src/api/decoders.ts` before the app reads it: a decoder narrows `unknown` into its type, drops keys the type does not name, and throws a `DecodeError` naming the path of a bad value (`execution.scenarioCount.PASSED: expected number`).

The golden fixtures, one JSON body per shape, per event type and per error code, live in `cli/internal/console/web/rest/testdata/golden/`. `configuration.json` and `vocabulary.json` are written from the real use case output by the CLI's usecase tests (with `-update`); the rest are hand-written. `TestFixturesDecode` decodes every one and expects it back unchanged, so a key the types do not know fails it: it is the drift alarm between the server and the UI. `TestEveryFixtureIsCovered` fails when a fixture file has no row in its table.

## CI

`ci.yaml` calls `.github/workflows/webapp.yaml`, in parallel with `plugin-sdk.yaml` and before `cli.yaml` (see the root [CI](../README.md#ci) for when); it also runs on its own from the Actions tab. It has four jobs, each one Make target, run in this order, each only once the one before it passes: `lint` (with `bun.lock` unchanged), `test`, `build` and `scan`. Each job that runs Bun installs the version `make -s print-BUN_VERSION` prints; `scan` installs only trivy. `build` runs `make webapp/build`, whose `tests/bundle.test.ts` owns the rules the bundle must obey, and uploads the bundle as `webapp-bundle`: `cli.yaml`'s build downloads it into the binaries and never rebuilds it. `scan` reads the SBOM `make webapp/sbom` writes from `bun.lock`, which leaves out dev dependencies and needs no install, and fails on a HIGH or CRITICAL vulnerability; the SBOM is kept as `webapp-sbom` either way. Exceptions to the gate are the root `.trivyignore.yaml`'s.
