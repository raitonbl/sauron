// Fonts are registered from TypeScript because Bun inlines a CSS @font-face url() as a
// data: URL, which the server's CSP (default-src 'self') blocks.

import interLatin400 from "@fontsource/inter/files/inter-latin-400-normal.woff2";
import interLatin500 from "@fontsource/inter/files/inter-latin-500-normal.woff2";
import interLatin600 from "@fontsource/inter/files/inter-latin-600-normal.woff2";
import interLatin700 from "@fontsource/inter/files/inter-latin-700-normal.woff2";
import interLatinExt400 from "@fontsource/inter/files/inter-latin-ext-400-normal.woff2";
import interLatinExt500 from "@fontsource/inter/files/inter-latin-ext-500-normal.woff2";
import interLatinExt600 from "@fontsource/inter/files/inter-latin-ext-600-normal.woff2";
import interLatinExt700 from "@fontsource/inter/files/inter-latin-ext-700-normal.woff2";
import monoLatin400 from "@fontsource/jetbrains-mono/files/jetbrains-mono-latin-400-normal.woff2";
import monoLatin700 from "@fontsource/jetbrains-mono/files/jetbrains-mono-latin-700-normal.woff2";
import monoLatinExt400 from "@fontsource/jetbrains-mono/files/jetbrains-mono-latin-ext-400-normal.woff2";
import monoLatinExt700 from "@fontsource/jetbrains-mono/files/jetbrains-mono-latin-ext-700-normal.woff2";
import groteskLatin500 from "@fontsource/space-grotesk/files/space-grotesk-latin-500-normal.woff2";
import groteskLatin700 from "@fontsource/space-grotesk/files/space-grotesk-latin-700-normal.woff2";
import groteskLatinExt500 from "@fontsource/space-grotesk/files/space-grotesk-latin-ext-500-normal.woff2";
import groteskLatinExt700 from "@fontsource/space-grotesk/files/space-grotesk-latin-ext-700-normal.woff2";

// Copied from the @fontsource packages' <weight>.css; the same for every family.
const LATIN =
  "U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD";
const LATIN_EXT =
  "U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C0,U+2113,U+2C60-2C7F,U+A720-A7FF";

interface Face {
  family: string;
  weight: string;
  latin: string;
  latinExt: string;
}

const FACES: readonly Face[] = [
  { family: "Space Grotesk", weight: "500", latin: groteskLatin500, latinExt: groteskLatinExt500 },
  { family: "Space Grotesk", weight: "700", latin: groteskLatin700, latinExt: groteskLatinExt700 },
  { family: "Inter", weight: "400", latin: interLatin400, latinExt: interLatinExt400 },
  { family: "Inter", weight: "500", latin: interLatin500, latinExt: interLatinExt500 },
  { family: "Inter", weight: "600", latin: interLatin600, latinExt: interLatinExt600 },
  // Status pills and the primary button are Inter bold.
  { family: "Inter", weight: "700", latin: interLatin700, latinExt: interLatinExt700 },
  { family: "JetBrains Mono", weight: "400", latin: monoLatin400, latinExt: monoLatinExt400 },
  { family: "JetBrains Mono", weight: "700", latin: monoLatin700, latinExt: monoLatinExt700 },
];

export function registerFonts(fonts: FontFaceSet = document.fonts): void {
  for (const { family, weight, latin, latinExt } of FACES) {
    for (const [url, unicodeRange] of [
      [latin, LATIN],
      [latinExt, LATIN_EXT],
    ] as const) {
      fonts.add(
        new FontFace(family, `url(${url}) format("woff2")`, {
          weight,
          unicodeRange,
          display: "swap",
        }),
      );
    }
  }
}
