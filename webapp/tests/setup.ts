import { GlobalRegistrator } from "@happy-dom/global-registrator";

// Bun's own, before happy-dom replaces them: dev/proxy.test.ts runs the proxy with these.
export const bunFetch = { fetch, Headers, Request, Response };

// A real origin, so location.pathname is "/" and history.pushState works.
GlobalRegistrator.register({ url: "http://localhost/" });

// Imported after happy-dom registers: testing-library's screen binds to the document it loads with.
const { configure } = await import("@testing-library/react");
// A page's first render can pass the default 1 s while the whole suite loads the machine.
configure({ asyncUtilTimeout: 3000 });
