import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { GlobalRegistrator } from "@happy-dom/global-registrator";
import type { FetchFn } from "../src/api/client";
import { proxyRequest, signIn, type Upstream } from "./proxy";

// The proxy runs in Bun, not a browser: happy-dom's Response drops Set-Cookie as a browser does.
beforeAll(async () => {
  await GlobalRegistrator.unregister();
});
afterAll(() => {
  GlobalRegistrator.register({ url: "http://localhost/" });
});

const UPSTREAM: Upstream = { origin: "http://127.0.0.1:53124", cookie: "session=abc" };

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

async function rejection(promise: Promise<unknown>): Promise<Error> {
  try {
    await promise;
  } catch (e) {
    if (e instanceof Error) return e;
  }
  throw new Error("expected a rejection");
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
          headers: { Cookie: "dev=1", Origin: "http://127.0.0.1:3000" },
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
          headers: { "Set-Cookie": "other=1", "X-Total-Count": "0" },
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
    expect(headers.get("Cookie")).toBe("session=abc");
    const sent = call?.init?.body;
    expect(sent == null ? undefined : await new Response(sent).text()).toBe(row.body);
    expect(response.status).toBe(200);
    expect(response.headers.get("Set-Cookie")).toBeNull();
    expect(response.headers.get("X-Total-Count")).toBe("0");
    expect(await response.text()).toBe("[]");
  });
});

describe("TestSignIn", () => {
  test("a redirect with a cookie: the origin and the cookie pair", async () => {
    // Arrange
    const { fetchFn, calls } = fakeFetch(
      () =>
        new Response(null, {
          status: 302,
          headers: { Location: "/", "Set-Cookie": "session=abc; HttpOnly; SameSite=Strict" },
        }),
    );

    // Act
    const upstream = await signIn("http://127.0.0.1:53124/?token=t0k", fetchFn);

    // Assert
    expect(upstream).toEqual({ origin: "http://127.0.0.1:53124", cookie: "session=abc" });
    expect(calls[0]?.url).toBe("http://127.0.0.1:53124/?token=t0k");
    expect(calls[0]?.init?.redirect).toBe("manual");
  });

  test("an answer without a cookie: rejects naming SAURON_URL", async () => {
    // Arrange
    const { fetchFn } = fakeFetch(() => new Response("no", { status: 401 }));

    // Act
    const error = await rejection(signIn("http://127.0.0.1:53124/?token=bad", fetchFn));

    // Assert
    expect(error.message).toContain("SAURON_URL");
  });
});
