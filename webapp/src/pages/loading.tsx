import type { JSX } from "react";
import { Logo } from "../components/logo";
import { SESSION_ENDED } from "../lib/messages";

export type LoadingStatus =
  | { kind: "starting" }
  | { kind: "ended" }
  | { kind: "unreachable"; onRetry: () => void };

interface LoadingProps {
  status: LoadingStatus;
}

export function Loading({ status }: LoadingProps): JSX.Element {
  return (
    <main className="loading">
      <Logo
        size={176}
        className="loading-logo"
        alt="Sauron icon: a molten-gold eye inside a circuit ring"
      />
      <h1 className="loading-title">sauron</h1>
      {status.kind === "starting" && (
        <div role="status" className="loading-status">
          <span aria-hidden="true" className="spinner" />
          <span>Starting…</span>
        </div>
      )}
      {status.kind === "ended" && (
        <p role="status" className="loading-status">
          {SESSION_ENDED}
        </p>
      )}
      {status.kind === "unreachable" && (
        <div role="status" className="loading-status loading-status-column">
          <p>Sauron is not answering.</p>
          <button type="button" className="button" onClick={status.onRetry}>
            Retry
          </button>
        </div>
      )}
    </main>
  );
}
