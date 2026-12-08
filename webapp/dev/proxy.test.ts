import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import type { FetchFn } from "../src/api/client";
import { bunFetch } from "../tests/setup";
import { proxyRequest } from "./proxy";

// The proxy runs in Bun, not a browser: happy-dom's fetch types would apply a browser's header rules. Only these
// are swapped, so the document other tests' screen is bound to stays.
const happyFetch = { fetch, Headers, Request, Response };
beforeAll(() => {
  Object.assign(globalThis, bunFetch);
});
afterAll(() => {
  Object.assign(globalThis, happyFetch);
});

const UPSTREAM = "http://127.0.0.1:53124";

interface Call {
  url: string;
  init: RequestInit | undefined;
}

function fakeFetch(answer: () => Response): { fetchFn: FetchFn; calls: Call[] } {
  const calls: Call[] = [];
  const fetchFn: FetchFn = async (url, init) => {
    calls.push({ url, init });
    return answer();
  };
  return { fetchFn, calls };
}

describe("TestProxyRequest", () => {
  interface Row {
    name: string;
    request: () => Request;
    url: string;
    method: string;
    body: string | undefined;
  }

  const rows: Row[] = [
    {
      name: "GET with a query",
      request: () =>
        new Request("http://127.0.0.1:3000/api/v1/execution?state=RUNNING", {
          headers: { Origin: "http://127.0.0.1:3000" },
        }),
      url: "http://127.0.0.1:53124/api/v1/execution?state=RUNNING",
      method: "GET",
      body: undefined,
    },
    {
      name: "POST with a body",
      request: () =>
        new Request("http://127.0.0.1:3000/api/v1/validation", {
          method: "POST",
          headers: { "Content-Type": "application/json", Origin: "http://127.0.0.1:3000" },
          body: '{"path":"/x"}',
        }),
      url: "http://127.0.0.1:53124/api/v1/validation",
      method: "POST",
      body: '{"path":"/x"}',
    },
  ];

  test.each(rows)("$name", async (row) => {
    // Arrange
    const { fetchFn, calls } = fakeFetch(
      () =>
        new Response("[]", {
          status: 200,
          headers: { "X-Total-Count": "0" },
        }),
    );

    // Act
    const response = await proxyRequest(row.request(), UPSTREAM, fetchFn);

    // Assert
    expect(calls).toHaveLength(1);
    const call = calls[0];
    expect(call?.url).toBe(row.url);
    expect(call?.init?.method).toBe(row.method);
    const headers = new Headers(call?.init?.headers);
    expect(headers.get("Host")).toBe("127.0.0.1:53124");
    expect(headers.get("Origin")).toBe("http://127.0.0.1:53124");
    const sent = call?.init?.body;
    expect(sent == null ? undefined : await new Response(sent).text()).toBe(row.body);
    expect(response.status).toBe(200);
    expect(response.headers.get("X-Total-Count")).toBe("0");
    expect(await response.text()).toBe("[]");
  });
});
