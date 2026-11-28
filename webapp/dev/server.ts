// The dev server. /api goes to the golden fixtures (--fixtures) or to the sauron that
// SAURON_URL names; everything else is the app in development mode, or with --dist the built
// bundle under the server's content security policy.
import { join, resolve, sep } from "node:path";
import index from "../src/index.html";
import { fixtureResponse, GOLDEN_DIR } from "./fixtures";
import { proxyRequest, signIn } from "./proxy";

const PORT = 3000;
const HOSTNAME = "127.0.0.1";
const DIST = resolve(import.meta.dir, "../../cli/internal/server/webapp/static");
const CSP = "default-src 'self'";

const fixtures = process.argv.includes("--fixtures");
const dist = process.argv.includes("--dist");

async function apiHandler(): Promise<(request: Request) => Promise<Response>> {
  if (fixtures) {
    const read = (file: string): Promise<unknown> => Bun.file(join(GOLDEN_DIR, file)).json();
    return async (request) =>
      (await fixtureResponse(request, read)) ?? new Response("not found", { status: 404 });
  }
  const printed = process.env.SAURON_URL;
  if (printed === undefined || printed === "") {
    console.error("SAURON_URL is not set: set it to the URL sauron prints, or use --fixtures");
    process.exit(1);
  }
  const upstream = await signIn(printed);
  return (request) => proxyRequest(request, upstream);
}

// A path that is no file answers index.html, as sauron does for client routes.
async function distFile(request: Request): Promise<Response> {
  const path = resolve(DIST, `.${decodeURIComponent(new URL(request.url).pathname)}`);
  const file = Bun.file(path);
  if (path.startsWith(`${DIST}${sep}`) && (await file.exists())) return new Response(file);
  return new Response(Bun.file(join(DIST, "index.html")));
}

function withCsp(handler: (request: Request) => Promise<Response>) {
  return async (request: Request): Promise<Response> => {
    const response = await handler(request);
    response.headers.set("Content-Security-Policy", CSP);
    return response;
  };
}

const api = await apiHandler();

const server = Bun.serve({
  port: PORT,
  hostname: HOSTNAME,
  development: !dist,
  // The event stream is idle between keep-alives; never close it for that.
  idleTimeout: 0,
  routes: dist
    ? { "/api/*": withCsp(api), "/*": withCsp(distFile) }
    : { "/api/*": api, "/*": index },
});

console.log(
  `${server.url} (${fixtures ? "fixtures" : "proxy"}${dist ? ", built bundle under the CSP" : ""})`,
);
