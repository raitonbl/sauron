import type { FetchFn } from "../src/api/client";

export interface Upstream {
  origin: string;
  cookie: string;
}

// Signs in the way a browser does with the URL sauron prints, keeping the session cookie.
export async function signIn(printedUrl: string, fetchFn: FetchFn = fetch): Promise<Upstream> {
  const response = await fetchFn(printedUrl, { redirect: "manual" });
  const setCookie = response.headers.get("Set-Cookie");
  const pair = setCookie?.split(";")[0]?.trim();
  if (pair === undefined || pair === "") {
    throw new Error(
      `signing in with SAURON_URL answered ${response.status} without a session cookie: set SAURON_URL to the URL sauron prints, token included`,
    );
  }
  return { origin: new URL(printedUrl).origin, cookie: pair };
}

// sauron accepts only its own Host and Origin and its own session cookie, so all three are rewritten.
export async function proxyRequest(
  request: Request,
  upstream: Upstream,
  fetchFn: FetchFn = fetch,
): Promise<Response> {
  const url = new URL(request.url);
  const headers = new Headers(request.headers);
  headers.set("Host", new URL(upstream.origin).host);
  headers.set("Origin", upstream.origin);
  headers.set("Cookie", upstream.cookie);
  // An uncompressed answer can be streamed back as it arrives.
  headers.delete("Accept-Encoding");
  const hasBody = request.method !== "GET" && request.method !== "HEAD";
  const answer = await fetchFn(`${upstream.origin}${url.pathname}${url.search}`, {
    method: request.method,
    headers,
    body: hasBody ? await request.arrayBuffer() : undefined,
    redirect: "manual",
  });
  const back = new Headers(answer.headers);
  back.delete("Set-Cookie");
  back.delete("Content-Encoding");
  back.delete("Content-Length");
  return new Response(answer.body, {
    status: answer.status,
    statusText: answer.statusText,
    headers: back,
  });
}
