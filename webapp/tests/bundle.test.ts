import { expect, test } from "bun:test";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { type BundleFile, scanBundle } from "../scripts/bundle-check";

const DIST = join(import.meta.dir, "../../cli/internal/console/server/ui/static");
const TEXT = /\.(html|js|css)$/;

function readBundle(): BundleFile[] {
  return readdirSync(DIST, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => {
      const path = join(entry.parentPath, entry.name).slice(DIST.length + 1);
      return TEXT.test(path) ? { path, text: readFileSync(join(DIST, path), "utf8") } : { path };
    });
}

test("TestBundle obeys the bundle rules", () => {
  // Arrange
  const files = readBundle();

  // Act
  const violations = scanBundle(files);

  // Assert
  expect(violations).toEqual([]);
  expect(files.filter((f) => f.path.endsWith(".woff2")).length).toBe(14);
});
