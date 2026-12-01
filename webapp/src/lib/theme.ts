export type Theme = "dark" | "light";

export const THEME_KEY = "sauron.theme";

export function initialTheme(stored: string | null, prefersLight: boolean): Theme {
  if (stored === "dark" || stored === "light") {
    return stored;
  }
  return prefersLight ? "light" : "dark";
}
