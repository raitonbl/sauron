import { type JSX, useId, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Execution } from "../api/types";
import { Icon } from "../components/icon";
import { Modal } from "../components/modal";
import { useResource } from "../hooks/use-resource";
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
  const location =
    project.status === "ready" ? projectLocation(project.value, execution.commit) : execution.path;
  const fields = [
    { label: "Project", value: location },
    { label: "Report", value: execution.reportDirectory },
  ];
  const copy = (label: string, value: string): void => {
    navigator.clipboard.writeText(value).then(
      () => setCopied(`${label} path copied.`),
      () => setCopied(`Could not copy the ${label.toLowerCase()} path.`),
    );
  };

  return (
    <Modal title="Access the Report" open={true} onClose={onClose} className="report-dialog">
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
            <button
              type="button"
              className="button button-primary"
              aria-label={`Copy the ${label.toLowerCase()} path`}
              onClick={() => copy(label, value)}
            >
              <Icon name="copy" size={16} />
              Copy
            </button>
          </div>
        </div>
      ))}
      <p className="visually-hidden" aria-live="polite">
        {copied}
      </p>
      <p role="status" className="report-status">
        <span className="badge badge-complete">
          <span aria-hidden="true" className="badge-dot" />
          READY
        </span>
        Written while the execution ran. It is kept until the execution is removed.
      </p>
      <div className="stop-actions">
        <button type="button" className="button" onClick={onClose}>
          Close
        </button>
      </div>
    </Modal>
  );
}
