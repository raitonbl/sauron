import { createRoot } from "react-dom/client";
import { App } from "./app";
import { registerFonts } from "./fonts";
import { applyInitialTheme } from "./hooks/use-theme";

registerFonts();
applyInitialTheme();

const root = document.getElementById("root");
if (root === null) {
  throw new Error("index.html has no #root element");
}
createRoot(root).render(<App />);
