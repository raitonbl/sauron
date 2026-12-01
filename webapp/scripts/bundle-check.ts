export interface BundleFile {
  path: string;
  text?: string;
}

export interface Violation {
  path: string;
  rule: BundleRule;
  found: string;
}

export type BundleRule =
  | "outside-url"
  | "source-map"
  | "unhashed-asset"
  | "relative-asset-url"
  | "inline-script"
  | "inline-style"
  | "data-url"
  | "unexpected-file"
  | "missing-licence";

// The inert strings React's production build carries (XML namespaces and the text of its
// error messages). They are never fetched; the user decided this exact allowlist.
export const ALLOWED_URLS: readonly string[] = [
  "http://www.w3.org/2000/svg",
  "http://www.w3.org/1999/xlink",
  "http://www.w3.org/XML/1998/namespace",
  "http://www.w3.org/1998/Math/MathML",
  "https://react.dev/errors/",
];

const REQUIRED_LICENCES: readonly string[] = [
  "licenses/inter-OFL.txt",
  "licenses/space-grotesk-OFL.txt",
  "licenses/jetbrains-mono-OFL.txt",
  "licenses/react-MIT.txt",
  "licenses/react-dom-MIT.txt",
  "licenses/scheduler-MIT.txt",
];

const URL_PATTERN = /(?:https?:)?\/\/[a-z0-9.-]+\.[a-z]{2,}[^\s"'`)<>]*/gi;
const ASSET_EXTENSION = /\.(js|css|woff2|png)$/;
const HASHED_ASSET = /^[^/]+-[a-z0-9]{8}\.(js|css|woff2|png)$/;
const LICENCE_FILE = /^licenses\/[^/]+\.txt$/;
const ATTRIBUTE_URL = /\b(?:src|href)\s*=\s*["']([^"']*)["']/gi;
const SCHEME_OR_PROTOCOL_RELATIVE = /^(?:[a-z][a-z0-9+.-]*:|\/\/)/i;
const SCRIPT_TAG = /<script\b[^>]*>/gi;
const STYLE_ELEMENT = /<style\b[^>]*>/gi;
const STYLE_ATTRIBUTE = /<[a-z][^>]*\sstyle\s*=/gi;
const CSS_DATA_URL = /url\(\s*["']?data:[^)]*/gi;
const HTML_DATA_URL = /\b(?:src|href)\s*=\s*["']data:[^"']*/gi;

export function scanBundle(files: readonly BundleFile[]): Violation[] {
  const violations: Violation[] = [];
  for (const file of files) {
    violations.push(...scanName(file.path));
    if (file.text !== undefined && !file.path.startsWith("licenses/")) {
      violations.push(...scanText(file.path, file.text));
    }
  }
  const paths = new Set(files.map((f) => f.path));
  for (const licence of REQUIRED_LICENCES) {
    if (!paths.has(licence)) {
      violations.push({ path: licence, rule: "missing-licence", found: licence });
    }
  }
  return violations;
}

function scanName(path: string): Violation[] {
  if (path === "index.html" || path === ".gitkeep" || LICENCE_FILE.test(path)) {
    return [];
  }
  if (path.endsWith(".map")) {
    return [{ path, rule: "source-map", found: path }];
  }
  if (!ASSET_EXTENSION.test(path)) {
    return [{ path, rule: "unexpected-file", found: path }];
  }
  if (!HASHED_ASSET.test(path)) {
    return [{ path, rule: "unhashed-asset", found: path }];
  }
  return [];
}

function scanText(path: string, text: string): Violation[] {
  const violations: Violation[] = [];
  const add = (rule: BundleRule, found: string): void => {
    violations.push({ path, rule, found });
  };

  for (const [url] of text.matchAll(URL_PATTERN)) {
    if (!ALLOWED_URLS.includes(url)) {
      add("outside-url", url);
    }
  }
  if (text.includes("sourceMappingURL=")) {
    add("source-map", "sourceMappingURL=");
  }
  if (path.endsWith(".css")) {
    for (const [found] of text.matchAll(CSS_DATA_URL)) {
      add("data-url", found);
    }
  }
  if (path.endsWith(".html")) {
    violations.push(...scanHtml(path, text));
  }
  return violations;
}

function scanHtml(path: string, text: string): Violation[] {
  const violations: Violation[] = [];
  const add = (rule: BundleRule, found: string): void => {
    violations.push({ path, rule, found });
  };

  for (const [found, url = ""] of text.matchAll(ATTRIBUTE_URL)) {
    if (!url.startsWith("/") && !SCHEME_OR_PROTOCOL_RELATIVE.test(url)) {
      add("relative-asset-url", found);
    }
  }
  for (const [tag] of text.matchAll(SCRIPT_TAG)) {
    if (!/\ssrc\s*=/i.test(tag)) {
      add("inline-script", tag);
    }
  }
  for (const [found] of text.matchAll(STYLE_ELEMENT)) {
    add("inline-style", found);
  }
  for (const [found] of text.matchAll(STYLE_ATTRIBUTE)) {
    add("inline-style", found);
  }
  for (const [found] of text.matchAll(HTML_DATA_URL)) {
    add("data-url", found);
  }
  return violations;
}
