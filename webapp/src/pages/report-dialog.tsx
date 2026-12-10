import { type JSX, useId, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Execution } from "../api/types";
import { Button } from "../components/button";
import { Icon } from "../components/icon";
import { Modal } from "../components/modal";
import { useResource } from "../hooks/use-resource";
import { displayName } from "../lib/execution";
import { projectLocation } from "../lib/project";

interface ReportDialogProps {
  client: ApiClient;
  // A finished execution: the report is written while it runs and kept with it.
  execution: Execution;
  onClose: () => void;
}

export function ReportDialog({ client, execution, onClose }: ReportDialogProps): JSX.Element {
  const id = useId();
  const [copied, setCopied] = useState("");
  const project = useResource(`project:${execution.project}`, () =>
    client.getProject(execution.project),
  );
  // Until the project answers, or if it is gone, the execution's own record of where it came from.
  // A Git project is given twice: on the branch the execution ran, and pinned at its commit.
  const ready = project.status === "ready" ? project.value : undefined;
  const branch = ready === undefined ? execution.path : projectLocation(ready, execution.ref);
  const pinned =
    ready === undefined || execution.commit === undefined
      ? branch
      : projectLocation(ready, execution.commit);
  const fields = [
    { label: "Project", value: branch },
    ...(pinned === branch ? [] : [{ label: "Commit", value: pinned }]),
    { label: "Report", value: execution.reportDirectory },
  ];
  const copy = (label: string, value: string): void => {
    navigator.clipboard.writeText(value).then(
      () => setCopied(`${label} URI copied.`),
      () => setCopied(`Could not copy the ${label.toLowerCase()} URI.`),
    );
  };

  return (
    <Modal
      title="Access the report"
      open={true}
      size="wide"
      onClose={onClose}
      actions={<Button onClick={onClose}>Close</Button>}
    >
      <p className="muted report-subject">{displayName(execution)}</p>
      {fields.map(({ label, value }) => (
        <div key={label} className="field">
          <label htmlFor={`${id}-${label}`} className="field-label">
            {label}
          </label>
          <div className="report-path">
            <input
              id={`${id}-${label}`}
              type="text"
              className="input input-mono report-input"
              readOnly
              value={value}
            />
            <Button
              icon="copy"
              aria-label={`Copy the ${label.toLowerCase()} URI`}
              onClick={() => copy(label, value)}
            >
              Copy
            </Button>
          </div>
        </div>
      ))}
      <p className="visually-hidden" aria-live="polite">
        {copied}
      </p>
      <p role="status" className="report-status">
        <span className="badge badge-passed">
          <Icon name="check" size={12} />
          READY
        </span>
        Written while the execution ran. It is kept until the execution is removed.
      </p>
    </Modal>
  );
}
