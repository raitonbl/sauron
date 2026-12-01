import { useCallback, useEffect, useState } from "react";
import { initialTheme, THEME_KEY, type Theme } from "../lib/theme";

function stored(): string | null {
  try {
    return window.localStorage.getItem(THEME_KEY);
  } catch {
    return null;
  }
}

function store(theme: Theme): void {
  try {
    window.localStorage.setItem(THEME_KEY, theme);
  } catch {
    // Storage blocked: the choice lasts for this page only.
  }
}

function current(): Theme {
  const shown = document.documentElement.dataset.theme;
  if (shown === "dark" || shown === "light") {
    return shown;
  }
  return initialTheme(stored(), window.matchMedia("(prefers-color-scheme: light)").matches);
}

// Called once before the first render, so the page never flashes the other theme.
export function applyInitialTheme(): void {
  document.documentElement.dataset.theme = current();
}

export function useTheme(): { theme: Theme; toggle: () => void } {
  const [theme, setTheme] = useState<Theme>(current);
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
  }, [theme]);
  const toggle = useCallback((): void => {
    setTheme((was) => {
      const next = was === "dark" ? "light" : "dark";
      store(next);
      return next;
    });
  }, []);
  return { theme, toggle };
}
