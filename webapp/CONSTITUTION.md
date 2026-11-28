# Web constitution

The rules of `webapp/`. They add to the root [CONSTITUTION](../CONSTITUTION.md) and, within `webapp/`, win on conflict. What the code does and how it is laid out is in [README.md](README.md).

## The bundle

- **The bundle loads nothing from outside.** `scanBundle` enforces it on every build; the strings it allows are listed in `scripts/bundle-check.ts` and nowhere else.
- **No inline script or style, and no `data:` URL.** The server's CSP is `default-src 'self'`.
- **Fonts are imported from TypeScript, never from CSS.**
- **Dependencies are exact versions, and `bun.lock` is committed.**
- **A runtime dependency is added only with its licence copied into `dist/licenses/`.**

## The API

- **A response is `unknown` until a decoder of `src/api/decoders.ts` narrowed it; no `as` cast on API data.**
- **A sensitive entry has no `value` in the types; the decoder drops one that arrives.**
- **Live state comes only through `watch`: the stream opens before the GET and events at or below the GET's `X-Event-Id` are dropped.** No page opens an `EventSource` or polls state.
- **An `apply` function is idempotent.**

## Components

- **One component per file, its props typed by an `interface`.**
- **A component renders.** Fetching, timers, `history` and `localStorage` are in `src/hooks`; decisions are in `src/lib` and `src/state`.
- **Colours come only from the tokens of `src/styles/tokens.css`.**
- **A link built from API data goes through `safeHref`.**
- **`button` for actions, `Link` for navigation, a `label` on every input, dialogs through `Modal`.**

## Masking

- **A sensitive entry or setting is drawn by `MaskedValue`, which takes no value.**
- **A page never hides an entry the API returned.**

## Tests

- **A test sits beside the file it tests, is table-driven (`test.each`) and has `// Arrange`, `// Act`, `// Assert`.**
- **A page test reads the golden fixtures and never invents a response shape**, except to prove a rule about a wrong one.
