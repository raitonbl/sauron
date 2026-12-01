const SAFE_PROTOCOLS: ReadonlySet<string> = new Set(["http:", "https:"]);

// Only absolute http(s) URLs: parsed without a base, a relative or protocol-relative one throws.
// No regular expression: its "//" reads as an outside URL to the bundle check.
export function safeHref(url: string | undefined): string | undefined {
  if (url === undefined) {
    return undefined;
  }
  try {
    return SAFE_PROTOCOLS.has(new URL(url).protocol) ? url : undefined;
  } catch {
    return undefined;
  }
}
