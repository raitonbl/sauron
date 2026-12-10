import { type JSX, useState } from "react";
import { isApiError } from "../api/client";
import type { Execution } from "../api/types";
import { Button } from "../components/button";
import { ErrorNotice } from "../components/error-notice";
import { Modal } from "../components/modal";
import { displayName, totalOf } from "../lib/execution";

interface StopDialogProps {
  execution: Execution;
  onClose: () => void;
  onStop: () => Promise<void>;
}

type Attempt = { status: "idle" } | { status: "busy" } | { status: "failed"; error: unknown };

export function StopDialog({ execution, onClose, onStop }: StopDialogProps): JSX.Element {
  const name = displayName(execution);
  const [attempt, setAttempt] = useState<Attempt>({ status: "idle" });
  const { RUNNING: running, PENDING: pending } = execution.scenarioCount;
  const finished = totalOf(execution.scenarioCount) - running - pending;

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
    <Modal
      title={
        <>
          Stop <span className="modal-subject">{name}</span>?
        </>
      }
      open={true}
      onClose={onClose}
      actions={
        <>
          <Button onClick={onClose}>Keep running</Button>
          <Button
            variant="destructive"
            icon="stop"
            disabled={attempt.status === "busy"}
            onClick={stop}
          >
            Stop
          </Button>
        </>
      }
    >
      <ul className="stop-consequences">
        <li>
          In the <strong>{running} running</strong> {running === 1 ? "scenario" : "scenarios"}, the
          current step fails and its cleanup runs.
        </li>
        <li>
          The <strong>{pending} pending</strong>{" "}
          {pending === 1 ? "scenario is skipped." : "scenarios are skipped."}
        </li>
        <li>
          {finished === 1
            ? "The 1 scenario that already finished keeps its result."
            : `The ${finished} scenarios that already finished keep their results.`}
        </li>
      </ul>
      {attempt.status === "failed" && <ErrorNotice error={attempt.error} />}
    </Modal>
  );
}
