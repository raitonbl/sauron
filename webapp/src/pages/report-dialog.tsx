import { type JSX, useId, useState } from "react";
import type { Execution } from "../api/types";
import { Icon } from "../components/icon";
import { Modal } from "../components/modal";
import { StateBadge } from "../components/state-badge";
import { reportStatus } from "../lib/execution";

interface ReportDialogProps {
  execution: Execution;
  onClose: () => void;
}

export function ReportDialog({ execution, onClose }: ReportDialogProps): JSX.Element {
  const id = useId();
  const [copied, setCopied] = useState("");
  const fields = [
    { label: "Collection", value: execution.path },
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
        <StateBadge state={execution.state} />
        {reportStatus(execution.state)}
      </p>
      <div className="stop-actions">
        <button type="button" className="button" onClick={onClose}>
          Close
        </button>
      </div>
    </Modal>
  );
}
