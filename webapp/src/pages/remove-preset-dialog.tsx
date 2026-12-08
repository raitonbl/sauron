import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Preset, Project } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { Modal } from "../components/modal";
import { plural } from "../lib/format";

interface RemovePresetDialogProps {
  client: ApiClient;
  project: Project;
  preset: Preset;
  onClose: () => void;
  onRemoved: () => void;
}

export function RemovePresetDialog({
  client,
  project,
  preset,
  onClose,
  onRemoved,
}: RemovePresetDialogProps): JSX.Element {
  const [removing, setRemoving] = useState(false);
  const [error, setError] = useState<unknown>();
  const remove = (): void => {
    setRemoving(true);
    setError(undefined);
    client.removePreset(project.name, preset.name).then(onRemoved, (e: unknown) => {
      setRemoving(false);
      setError(e);
    });
  };
  return (
    <Modal open title={`Remove the preset ${preset.name}?`} onClose={onClose}>
      <p>
        Removing deletes <code>{preset.file}</code>
        {project.kind === "git" ? " from the clone." : " from the project's folder."}
      </p>
      {preset.numberOfScenarios > 0 && (
        <p role="note" className="notice">
          {plural(preset.numberOfScenarios, "scenario is", "scenarios are")} tagged{" "}
          <code>{preset.tag}</code>. They run without a preset, and validation reports the tag.
        </p>
      )}
      {error !== undefined && <ErrorNotice error={error} />}
      <div className="leave-actions">
        <button type="button" className="button" onClick={onClose}>
          Cancel
        </button>
        <button type="button" className="button button-danger" disabled={removing} onClick={remove}>
          <Icon name="trash" />
          Remove preset
        </button>
      </div>
    </Modal>
  );
}
