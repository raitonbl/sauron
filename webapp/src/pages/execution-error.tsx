import type { JSX, ReactNode } from "react";
import type { Execution } from "../api/types";
import { Link } from "../components/link";

interface ExecutionErrorProps {
  // An ERRORED execution.
  execution: Execution;
}

type ErrorCode = NonNullable<Execution["errorCode"]>;

const TITLES: Readonly<Record<ErrorCode, string>> = {
  INTERRUPTED: "Sauron stopped while it ran",
  NOT_STARTED: "The run could not be started",
  PROJECT: "The project could not be read",
  INTERNAL: "Sauron hit an error",
};

const CAUSES: Readonly<Record<ErrorCode, string>> = {
  INTERRUPTED: "Sauron was stopped before the execution finished.",
  NOT_STARTED: "Sauron could not start the run.",
  PROJECT: "Sauron could not read the project when the run began.",
  INTERNAL: "The execution ended on an error Sauron did not expect.",
};

function remedy(execution: Execution, code: ErrorCode): ReactNode {
  switch (code) {
    case "NOT_STARTED":
      return (
        <>
          Check the engine in <Link to={{ page: "configuration" }}>Configuration</Link>, then retry.
        </>
      );
    case "PROJECT":
      return (
        <>
          Check the project's{" "}
          <Link to={{ page: "project", name: execution.project, tab: "settings" }}>Settings</Link>,
          then retry.
        </>
      );
    default:
      return "Retry to run it again.";
  }
}

// What failed and what to do, in the counters' place: an errored execution's counts say little.
export function ExecutionError({ execution }: ExecutionErrorProps): JSX.Element {
  // An execution recorded before errors had a class has none.
  const code = execution.errorCode ?? "INTERNAL";
  const { PASSED, FAILED, ERRORED } = execution.scenarioCount;
  return (
    <div role="alert" className="execution-error">
      <h2 className="execution-error-title">{TITLES[code]}</h2>
      <p>
        {CAUSES[code]}
        {PASSED + FAILED + ERRORED === 0 && " No scenario was run."}
      </p>
      {execution.error !== undefined && (
        <pre className="execution-error-text">{execution.error}</pre>
      )}
      <p className="execution-error-remedy">
        {remedy(execution, code)} The report holds the full error.
      </p>
    </div>
  );
}
