import { type JSX, useId, useState } from "react";
import { isApiError } from "../api/client";
import type { Execution } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { Modal } from "../components/modal";
import { displayName } from "../lib/execution";

interface StopDialogProps {
  execution: Execution;
  onClose: () => void;
  onStop: () => Promise<void>;
}

type Attempt = { status: "idle" } | { status: "busy" } | { status: "failed"; error: unknown };

export function StopDialog({ execution, onClose, onStop }: StopDialogProps): JSX.Element {
  const name = displayName(execution);
  const inputId = useId();
  const hintId = useId();
  const [typed, setTyped] = useState("");
  const [attempt, setAttempt] = useState<Attempt>({ status: "idle" });
  const { RUNNING: running, WAITING: waiting } = execution.scenarioCount;

  const stop = async (): Promise<void> => {
    setAttempt({ status: "busy" });
    try {
      await onStop();
      onClose();
    } catch (error) {
      // The stream already shows the execution finished; there is nothing left to stop.
      if (isApiError(error, "ALREADY_FINISHED")) {
        onClose();
        return;
      }
      setAttempt({ status: "failed", error });
    }
  };

  return (
    <Modal title={`Stop ${name}?`} open={true} onClose={onClose}>
      <p className="stop-text">
        Stopping cancels the execution. The{" "}
        <strong className="stop-running">{running} running</strong> and the{" "}
        <strong>{waiting} waiting</strong> scenarios will be cancelled.
      </p>
      <div className="field">
        <label htmlFor={inputId} className="field-label">
          Type <strong className="stop-name">{name}</strong> to confirm
        </label>
        <input
          id={inputId}
          className="input stop-input"
          autoComplete="off"
          aria-describedby={hintId}
          value={typed}
          onChange={(e) => setTyped(e.target.value)}
        />
        <p id={hintId} className="stop-hint">
          The button unlocks when the name matches.
        </p>
      </div>
      {attempt.status === "failed" && <ErrorNotice error={attempt.error} />}
      <div className="stop-actions">
        <button type="button" className="button" onClick={onClose}>
          Keep running
        </button>
        <button
          type="button"
          className="button button-danger"
          disabled={typed !== name || attempt.status === "busy"}
          onClick={stop}
        >
          Stop
        </button>
      </div>
    </Modal>
  );
}
