import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Preset, Project } from "../api/types";
import { Button } from "../components/button";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { Modal } from "../components/modal";
import { useResource } from "../hooks/use-resource";
import { plural } from "../lib/format";

interface RemovePresetDialogProps {
  client: ApiClient;
  project: Project;
  preset: Preset;
  onClose: () => void;
  onRemoved: () => void;
}

// How many of the scenarios that lose the preset are named.
const SHOWN = 5;

export function RemovePresetDialog({
  client,
  project,
  preset,
  onClose,
  onRemoved,
}: RemovePresetDialogProps): JSX.Element {
  const [removing, setRemoving] = useState(false);
  const [error, setError] = useState<unknown>();
  const scenarios = useResource(`preset-scenarios:${project.name}:${preset.name}`, () =>
    client.listPresetScenarios(project.name, preset.name, SHOWN),
  );
  // Until the scenarios are read, or when they cannot be, the preset's own count stands.
  const users =
    scenarios.status === "ready" ? scenarios.value.totalCount : preset.numberOfScenarios;
  const named = scenarios.status === "ready" ? scenarios.value.items : [];
  const remove = (): void => {
    setRemoving(true);
    setError(undefined);
    client.removePreset(project.name, preset.name).then(onRemoved, (e: unknown) => {
      setRemoving(false);
      setError(e);
    });
  };
  return (
    <Modal
      open
      title={
        <>
          Remove preset <span className="modal-subject">{preset.name}</span>?
        </>
      }
      onClose={onClose}
      actions={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="destructive" icon="trash" disabled={removing} onClick={remove}>
            Remove preset
          </Button>
        </>
      }
    >
      <p>
        <span className="params-mono">{preset.file}</span> is removed from the project.
      </p>
      {users > 0 && (
        <div role="status" className="preset-remove-users">
          <Icon name="warning" size={15} />
          <div className="preset-remove-text">
            <p>
              <strong>{plural(users, "scenario uses it", "scenarios use it")}</strong> through{" "}
              <span className="params-mono">{preset.tag}</span>. {users === 1 ? "It" : "They"} will
              run with the shared values until the tag is taken off or the preset is added again.
            </p>
            {named.length > 0 && (
              <ul className="preset-remove-scenarios" aria-label="Scenarios that use it">
                {named.map((s) => (
                  <li key={`${s.path}:${s.line}`}>
                    <span className="params-mono">
                      {s.path}:{s.line}
                    </span>{" "}
                    {s.name}
                  </li>
                ))}
                {users > named.length && <li className="muted">and {users - named.length} more</li>}
              </ul>
            )}
          </div>
        </div>
      )}
      {error !== undefined && <ErrorNotice error={error} />}
    </Modal>
  );
}
