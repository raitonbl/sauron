# ADR-0039: The web API's contract is one hand-written OpenAPI document that the tests hold the samples to

Status: Accepted · Date: 2026-11-30 · Importance: normal

## Context

- The web app's pages and the server agree on the API only through code on each side: the server's types and the page's own decoders. Nothing states the contract in one place, so a change on one side reaches the other only when a page breaks.
- The server's tests already keep a sample of every body the API sends or takes: each response, the request that creates an execution, each error and each event of the stream. Those samples are compared with what the server writes, so they follow the code.
- The documentation site is the only specification, and it already publishes the CLI's schemas of the documents it exports.

## Decision

- **One OpenAPI 3.1 document is the web API's contract,** written by hand and kept beside the CLI's other schemas, so the documentation site publishes it with them.
- **It states the whole API:** every path and method, its parameters, request bodies and responses, the error body with every code it can carry, the collections of the work directory, and the event stream as a server-sent event stream whose every event envelope is a named schema.
- **The server's tests hold every sample to it:** each request sample against its operation's request body, each response sample against its operation's response for its status, each error sample against the error body, and each event sample, and each frame of the stream sample, against its envelope. Every route the server registers must be an operation of the document and every operation a route, and the status and body of every response the route tests receive must be one its operation declares. The document itself is validated against the OpenAPI 3.1 schema, and a sample the tests do not check fails them. The check uses pb33f's libopenapi and its validator, a test-only dependency with full OpenAPI 3.1 and JSON Schema 2020-12 support.
- **Since the samples follow the code and the document must accept the samples,** a change to the API on either side fails the tests until both agree.
- **The web app's types are generated from the document** with openapi-typescript, and its build fails when the generated types are stale; the decoders stay written by hand over those types.

[Web app](https://raitonbl.github.io/sauron/concepts/web-app/) states the outcome.

## Alternatives considered

**No API documentation:** the documentation site must be the only specification, and an API the web app and any other client depend on is part of it.

**The API's facts inside the web app's concept page:** a page of prose cannot be checked against the samples or generate the web app's types, and it would grow with every endpoint.

**A hand-written document with no check:** nothing would stop it drifting from the server the first time one side changes without the other.

**Generating the document from the Go code:** the server's types would become the contract instead of the document, and a change to them would change the contract silently.

**OpenAPI 3.2,** which describes a stream's items natively: the Go validator and the TypeScript generator do not clearly support it yet.

**OpenAPI 3.0:** it uses an older dialect of JSON Schema, while 3.1 uses JSON Schema 2020-12, as the CLI's other schemas do.

## Consequences

- A change to a body, a path, a status, an error code or an event changes the document, the samples and the server together, or the tests fail; the web app's types follow through generation.
- The event stream's schema in the document describes each frame's data, since OpenAPI 3.1 has no way to describe a stream's items; the operation's description says so.
- Enforced by the server's tests and the web app's check of its generated types.
- Published: [Web app](https://raitonbl.github.io/sauron/concepts/web-app/).
- Related: ADR-0018, ADR-0038.
