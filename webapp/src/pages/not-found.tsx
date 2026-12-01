import type { JSX } from "react";
import { Link } from "../components/link";

export function NotFound(): JSX.Element {
  return (
    <section className="not-found">
      <h1 className="page-title">Page not found</h1>
      <p className="muted">Nothing lives at this address.</p>
      <Link to={{ page: "home" }}>Back to Home</Link>
    </section>
  );
}
