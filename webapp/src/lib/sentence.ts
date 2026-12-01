export type SentencePart = { kind: "text"; value: string } | { kind: "placeholder"; name: string };

const PLACEHOLDER = /\{([^{}]+)\}/g;

export function splitSentence(text: string): SentencePart[] {
  const parts: SentencePart[] = [];
  let from = 0;
  for (const match of text.matchAll(PLACEHOLDER)) {
    if (match.index > from) {
      parts.push({ kind: "text", value: text.slice(from, match.index) });
    }
    parts.push({ kind: "placeholder", name: match[1] ?? "" });
    from = match.index + match[0].length;
  }
  if (from < text.length) {
    parts.push({ kind: "text", value: text.slice(from) });
  }
  return parts;
}
