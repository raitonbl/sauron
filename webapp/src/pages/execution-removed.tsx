import type { JSX } from "react";
import { Link } from "../components/link";

export function ExecutionRemoved(): JSX.Element {
  return (
    <section className="not-found">
      <p role="status" className="page-title">
        This execution was removed.
      </p>
      <Link to={{ page: "home" }}>Back to Home</Link>
    </section>
  );
}
