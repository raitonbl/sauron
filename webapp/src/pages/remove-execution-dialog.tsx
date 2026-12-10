import { type JSX, useState } from "react";
import { isApiError } from "../api/client";
import type { Execution } from "../api/types";
import { Button } from "../components/button";
import { ErrorNotice } from "../components/error-notice";
import { Modal } from "../components/modal";
import { displayName } from "../lib/execution";

interface RemoveExecutionDialogProps {
  // A finished execution.
  execution: Execution;
  onClose: () => void;
  onRemove: () => Promise<void>;
}

export function RemoveExecutionDialog({
  execution,
  onClose,
  onRemove,
}: RemoveExecutionDialogProps): JSX.Element {
  const [removing, setRemoving] = useState(false);
  const [error, setError] = useState<unknown>();

  const remove = (): void => {
    setRemoving(true);
    setError(undefined);
    onRemove().then(onClose, (e: unknown) => {
      // Already removed elsewhere: there is nothing left to remove.
      if (isApiError(e, "NOT_FOUND")) {
        onClose();
        return;
      }
      setRemoving(false);
      setError(e);
    });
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
          <Button variant="destructive" icon="trash" disabled={removing} onClick={remove}>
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
      {error !== undefined && <ErrorNotice error={error} />}
    </Modal>
  );
}
