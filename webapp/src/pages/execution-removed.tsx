import type { JSX } from "react";
import { Link } from "../components/link";

interface ExecutionRemovedProps {
  // The project the execution was of.
  project: string;
}

export function ExecutionRemoved({ project }: ExecutionRemovedProps): JSX.Element {
  return (
    <section className="not-found">
      <p role="status" className="page-title">
        This execution was removed.
      </p>
      <Link to={{ page: "project", name: project, tab: "executions" }}>Back to {project}</Link>
      <Link to={{ page: "home" }}>Back to Home</Link>
    </section>
  );
}
