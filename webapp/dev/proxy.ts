import type { FetchFn } from "../src/api/client";

// sauron accepts only its own Host and Origin, so both are rewritten to the origin it listens on.
export async function proxyRequest(
  request: Request,
  origin: string,
  fetchFn: FetchFn = fetch,
): Promise<Response> {
  const url = new URL(request.url);
  const headers = new Headers(request.headers);
  headers.set("Host", new URL(origin).host);
  headers.set("Origin", origin);
  // An uncompressed answer can be streamed back as it arrives.
  headers.delete("Accept-Encoding");
  const hasBody = request.method !== "GET" && request.method !== "HEAD";
  const answer = await fetchFn(`${origin}${url.pathname}${url.search}`, {
    method: request.method,
    headers,
    body: hasBody ? await request.arrayBuffer() : undefined,
    redirect: "manual",
  });
  const back = new Headers(answer.headers);
  back.delete("Content-Encoding");
  back.delete("Content-Length");
  return new Response(answer.body, {
    status: answer.status,
    statusText: answer.statusText,
    headers: back,
  });
}
