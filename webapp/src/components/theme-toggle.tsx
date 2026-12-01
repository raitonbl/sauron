import type { JSX } from "react";
import { useTheme } from "../hooks/use-theme";
import { Icon } from "./icon";

export function ThemeToggle(): JSX.Element {
  const { theme, toggle } = useTheme();
  return (
    <button type="button" className="theme-toggle" onClick={toggle}>
      <Icon name="theme" size={16} />
      {theme === "dark" ? "Light mode" : "Dark mode"}
    </button>
  );
}
