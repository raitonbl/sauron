import { expect, test } from "bun:test";
import { ALLOWED_URLS, type BundleFile, type BundleRule, scanBundle } from "./bundle-check";

const clean: readonly BundleFile[] = [
  {
    path: "index.html",
    text: `<!doctype html><html lang="en"><head><link rel="stylesheet" href="/index-ab12cd34.css"></head><body><div id="root"></div><script type="module" src="/index-ab12cd34.js"></script></body></html>`,
  },
  { path: "index-ab12cd34.js", text: `console.log("sauron")` },
  { path: "index-ab12cd34.css", text: `body{margin:0}` },
  { path: "inter-latin-400-normal-ab12cd34.woff2" },
  { path: "logo-ab12cd34.png" },
  { path: ".gitkeep" },
  { path: "licenses/inter-OFL.txt" },
  { path: "licenses/space-grotesk-OFL.txt" },
  { path: "licenses/jetbrains-mono-OFL.txt" },
  { path: "licenses/react-MIT.txt" },
  { path: "licenses/react-dom-MIT.txt" },
  { path: "licenses/scheduler-MIT.txt" },
];

function withText(path: string, text: string): BundleFile[] {
  const others = clean.filter((f) => f.path !== path);
  const original = clean.find((f) => f.path === path)?.text ?? "";
  return [...others, { path, text: `${original}${text}` }];
}

test.each<[string, readonly BundleFile[], BundleRule[]]>([
  ["clean bundle", clean, []],
  [
    "google fonts link",
    withText("index.html", `<link href="https://fonts.googleapis.com/css2?family=Inter">`),
    ["outside-url"],
  ],
  [
    "protocol-relative url in css",
    withText("index-ab12cd34.css", `a{background:url(//cdn.example/x.png)}`),
    ["outside-url"],
  ],
  ["react's allowed strings", withText("index-ab12cd34.js", ALLOWED_URLS.join(" ")), []],
  [
    "allowed prefix, other host path",
    withText("index-ab12cd34.js", `"https://react.dev/link/hooks"`),
    ["outside-url"],
  ],
  [
    "sourceMappingURL comment",
    withText("index-ab12cd34.js", `//# sourceMappingURL=index.js.map`),
    ["source-map"],
  ],
  [".map file", [...clean, { path: "index-ab12cd34.js.map" }], ["source-map"]],
  ["asset without a hash", [...clean, { path: "logo.png" }], ["unhashed-asset"]],
  [
    "relative src in index.html",
    withText("index.html", `<script type="module" src="./index-ab12cd34.js"></script>`),
    ["relative-asset-url"],
  ],
  ["inline script", withText("index.html", `<script>alert(1)</script>`), ["inline-script"]],
  ["style element", withText("index.html", `<style>a{}</style>`), ["inline-style"]],
  ["style attribute", withText("index.html", `<div style="color:red">`), ["inline-style"]],
  [
    "data url font",
    withText("index-ab12cd34.css", `@font-face{src:url(data:font/woff2;base64,AAAA)}`),
    ["data-url"],
  ],
  ["unknown extension", [...clean, { path: "x-ab12cd34.ttf" }], ["unexpected-file"]],
  [
    "no font licence",
    clean.filter((f) => f.path !== "licenses/inter-OFL.txt"),
    ["missing-licence"],
  ],
])("TestScanBundle %s", (_name, files, want) => {
  // Arrange: the row's files

  // Act
  const got = scanBundle(files).map((v) => v.rule);

  // Assert
  expect(got).toEqual(want);
});
