import { type JSX, useState } from "react";
import type { Execution } from "../api/types";
import { Button } from "../components/button";
import { ErrorNotice } from "../components/error-notice";
import { Modal } from "../components/modal";
import { displayName } from "../lib/execution";

interface ExecutionRemoveDialogProps {
  execution: Execution;
  onClose: () => void;
  // Removes the execution and leaves the page; the dialog shows a failure in place.
  onRemove: () => Promise<void>;
}

type Attempt = { status: "idle" } | { status: "busy" } | { status: "failed"; error: unknown };

export function ExecutionRemoveDialog({
  execution,
  onClose,
  onRemove,
}: ExecutionRemoveDialogProps): JSX.Element {
  const [attempt, setAttempt] = useState<Attempt>({ status: "idle" });
  const remove = async (): Promise<void> => {
    setAttempt({ status: "busy" });
    try {
      await onRemove();
    } catch (error) {
      setAttempt({ status: "failed", error });
    }
  };
  return (
    <Modal
      title={
        <>
          Remove <span className="modal-subject">{displayName(execution)}</span>?
        </>
      }
      open={true}
      onClose={onClose}
      actions={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button
            variant="destructive"
            icon="trash"
            disabled={attempt.status === "busy"}
            onClick={remove}
          >
            Remove execution
          </Button>
        </>
      }
    >
      <ul className="remove-consequences">
        <li>The execution leaves the history.</li>
        <li>Its report is deleted.</li>
        <li>The project and its other executions stay.</li>
      </ul>
      <p className="muted">This cannot be undone.</p>
      {attempt.status === "failed" && <ErrorNotice error={attempt.error} />}
    </Modal>
  );
}
