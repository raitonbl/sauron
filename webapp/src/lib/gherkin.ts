export type GherkinKind = "text" | "keyword" | "tag" | "string" | "template" | "comment";
export interface GherkinToken {
  kind: GherkinKind;
  text: string;
}

const KEYWORD =
  /^(\s*)(Feature:|Rule:|Background:|Scenario Outline:|Scenario Template:|Scenario:|Example:|Examples:|Scenarios:|Given|When|Then|And|But|\*)(?=\s|$)/;
// A quoted string, or a {{ … }} template, whichever comes first.
const INLINE = /"(?:[^"\\]|\\.)*"|\{\{.*?\}\}/g;

function inline(text: string): GherkinToken[] {
  const tokens: GherkinToken[] = [];
  let at = 0;
  for (const match of text.matchAll(INLINE)) {
    if (match.index > at) {
      tokens.push({ kind: "text", text: text.slice(at, match.index) });
    }
    tokens.push({ kind: match[0].startsWith('"') ? "string" : "template", text: match[0] });
    at = match.index + match[0].length;
  }
  if (at < text.length) {
    tokens.push({ kind: "text", text: text.slice(at) });
  }
  return tokens;
}

// One line of a feature file as tokens to colour; joined, their text is the line.
export function gherkinLine(line: string): GherkinToken[] {
  const trimmed = line.trimStart();
  const indent = line.slice(0, line.length - trimmed.length);
  const lead: GherkinToken[] = indent === "" ? [] : [{ kind: "text", text: indent }];
  if (trimmed.startsWith("#")) {
    return [...lead, { kind: "comment", text: trimmed }];
  }
  if (trimmed.startsWith("@")) {
    return [
      ...lead,
      ...trimmed
        .split(/(\s+)/)
        .filter((part) => part !== "")
        .map((part): GherkinToken => ({ kind: part.startsWith("@") ? "tag" : "text", text: part })),
    ];
  }
  const keyword = KEYWORD.exec(line);
  if (keyword === null) {
    return [...lead, ...inline(trimmed)];
  }
  const [whole, , word = ""] = keyword;
  return [...lead, { kind: "keyword", text: word }, ...inline(line.slice(whole.length))];
}
