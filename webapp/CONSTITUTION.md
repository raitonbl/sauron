# Web constitution

The rules of `webapp/`, by the pillars of the root [CONSTITUTION](../CONSTITUTION.md). What the code does and how it is laid out is in [README.md](README.md).

## I. Security

### Mandatory

- **The bundle loads nothing from outside** (`scanBundle`, which `make webapp/build` runs through `tests/bundle.test.ts`).
- **The strings `scanBundle` allows are listed in `scripts/bundle-check.ts` and nowhere else** (review).
- **No inline script or style, and no `data:` URL** (`scanBundle`).
- **A response is `unknown` until a decoder of `src/api/decoders.ts` narrowed it; no `as` cast on API data** (biome's `noExplicitAny`, partly; review).
- **A sensitive entry has no `value` in the types; the decoder drops one that arrives** (the types; review).
- **A link built from API data goes through `safeHref`** (review).
- **A sensitive entry or setting is drawn by `MaskedValue`, which takes no value** (the types).
- **A page never hides an entry the API returned** (review).

### Verification

`make webapp/build` runs `scanBundle`, in `webapp.yaml`'s `build` job; `make webapp/lint` runs `tsc` and biome, in its `lint` job. The rest is checked in review.

## IV. Readability and maintainability

### Mandatory

- **Colours come only from the tokens of `src/styles/tokens.css`** (review).
- **`button` for actions, `Link` for navigation, a `label` on every input, dialogs through `Modal`** (biome's `a11y` rules, `webapp/biome.json`; review).

### Recommended

- **One component per file, its props typed by an `interface`** (review).

### Verification

`make webapp/lint` runs biome, in `webapp.yaml`'s `lint` job. The rest is checked in review.

## V. Architecture and dependency management

### Mandatory

- **Live state comes only through `watch`: the stream opens before the GET and events at or below the GET's `X-Event-Id` are dropped.** No page opens an `EventSource` or polls state (review).
- **A component renders.** Fetching on render, timers, `history` and `localStorage` are in `src/hooks`; an event handler may call the client and hand the answer to state. Decisions are in `src/lib` and `src/state` (review).

### Verification

Review.

## VII. Reliability and observability

### Mandatory

- **An `apply` function is idempotent** (review).

### Verification

Review.

## VIII. Testing and quality

### Mandatory

- **A test sits beside the file it tests** (review).
- **A test is table-driven (`test.each`)** (review).
- **A test has `// Arrange`, `// Act`, `// Assert`** (review).
- **A page test reads the golden fixtures and never invents a response shape,** except to prove a rule about a wrong one (review).

### Verification

`make webapp/test` runs the tests, in `webapp.yaml`'s `test` job. Their shape is checked in review.

## IX. Build, CI/CD and supply-chain security

### Mandatory

- **Fonts are imported from TypeScript, never from CSS** (review).
- **Dependencies are exact versions** (review).
- **`bun.lock` is committed and matches `package.json`** (`make webapp/install`, `bun install --frozen-lockfile`, which fails on a stale lockfile; `webapp.yaml`'s lint, test and build jobs run it).
- **A runtime dependency is added only with its licence copied into the bundle's `licenses/` (`cli/internal/console/server/ui/static/licenses/`)** (`scripts/bundle-check.test.ts`, the licence list; review).

### Verification

`webapp.yaml`'s lint, test and build jobs check `bun.lock` as they install; `make webapp/test` runs `scripts/bundle-check.test.ts`, in its `test` job. The rest is checked in review.
