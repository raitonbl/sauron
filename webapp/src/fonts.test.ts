import { afterEach, beforeEach, expect, test } from "bun:test";
import { registerFonts } from "./fonts";

interface RecordedFace {
  family: string;
  source: string;
  weight: string | undefined;
  unicodeRange: string | undefined;
}

// happy-dom has no FontFace, so a recording stand-in replaces it.
class RecordingFontFace {
  readonly face: RecordedFace;
  constructor(family: string, source: string, descriptors?: FontFaceDescriptors) {
    this.face = {
      family,
      source,
      weight: descriptors?.weight,
      unicodeRange: descriptors?.unicodeRange,
    };
  }
}

const original = globalThis.FontFace;

beforeEach(() => {
  globalThis.FontFace = RecordingFontFace as unknown as typeof FontFace;
});

afterEach(() => {
  globalThis.FontFace = original;
});

function register(): RecordedFace[] {
  const added: RecordedFace[] = [];
  const fonts = {
    add(face: FontFace): void {
      added.push((face as unknown as RecordingFontFace).face);
    },
  };
  registerFonts(fonts as unknown as FontFaceSet);
  return added;
}

test.each<[string, string, string]>([
  ["Space Grotesk", "500", "space-grotesk"],
  ["Space Grotesk", "700", "space-grotesk"],
  ["Inter", "400", "inter"],
  ["Inter", "500", "inter"],
  ["Inter", "600", "inter"],
  ["Inter", "700", "inter"],
  ["JetBrains Mono", "400", "jetbrains-mono"],
  ["JetBrains Mono", "700", "jetbrains-mono"],
])("TestRegisterFonts %s %s has latin and latin-ext", (family, weight, file) => {
  // Arrange: the row's face

  // Act
  const faces = register().filter((f) => f.family === family && f.weight === weight);

  // Assert
  expect(faces.map((f) => f.source.includes(`${file}-latin-${weight}-`))).toContain(true);
  expect(faces.map((f) => f.source.includes(`${file}-latin-ext-${weight}-`))).toContain(true);
  expect(faces).toHaveLength(2);
  for (const face of faces) {
    expect(face.source).toEndWith(`) format("woff2")`);
    expect(face.unicodeRange).toBeTruthy();
  }
});

test("TestRegisterFonts adds sixteen faces", () => {
  // Arrange: nothing

  // Act
  const faces = register();

  // Assert
  expect(faces).toHaveLength(16);
});
