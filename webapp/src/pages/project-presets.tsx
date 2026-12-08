import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import { validate } from "../api/open-project";
import type { Preset, Project } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { useResource } from "../hooks/use-resource";
import { plural } from "../lib/format";
import { PRESET_TAG } from "../lib/scenario";
import { featuresOf } from "../state/files";
import { PresetDialog } from "./preset-dialog";
import { PresetItem } from "./preset-item";
import { RemovePresetDialog } from "./remove-preset-dialog";

interface ProjectPresetsProps {
  client: ApiClient;
  project: Project;
}

// The footer's count of the scenarios no preset names: the project's scenarios, read from the
// files as they are, less those the presets name; nothing when the files cannot be read.
function noneText(presets: readonly Preset[], total: number | undefined): string {
  if (total === undefined) {
    return "";
  }
  const none = Math.max(0, total - presets.reduce((n, p) => n + p.numberOfScenarios, 0));
  return ` ${none} of the ${plural(total, "scenario", "scenarios")} ${none === 1 ? "uses" : "use"} none and ${none === 1 ? "runs" : "run"} with the shared values.`;
}

export function ProjectPresets({ client, project }: ProjectPresetsProps): JSX.Element {
  // Bumped after a write, so that the presets are read again.
  const [reads, setReads] = useState(0);
  const [editing, setEditing] = useState<Preset | "new">();
  const [removing, setRemoving] = useState<Preset>();
  const resource = useResource(`presets:${project.name}:${reads}`, () =>
    Promise.all([
      client.listPresets(project.name),
      client.listProjectParameters(project.name),
      // Without a commit, the files as they are: no fetch.
      validate(client, project.name, undefined).then(
        (v) => featuresOf(v).reduce((n, f) => n + f.numberOfScenarios, 0),
        () => undefined,
      ),
    ]),
  );
  const saved = (): void => {
    setEditing(undefined);
    setRemoving(undefined);
    setReads((n) => n + 1);
  };
  const git = project.kind === "git";
  return (
    <section className="project-panel" aria-labelledby="presets-title">
      <div className="project-panel-head">
        <h2 id="presets-title" className="project-panel-title">
          Presets
        </h2>
        <p className="muted project-panel-lead">
          A preset is a named set of parameter values. A scenario tagged{" "}
          <code>{PRESET_TAG}&lt;name&gt;</code> runs with that preset's values; a parameter the
          preset leaves empty takes the shared value. Nothing here is a secret.
        </p>
        <button
          type="button"
          className="button button-primary"
          disabled={resource.status !== "ready"}
          onClick={() => setEditing("new")}
        >
          <Icon name="plus" />
          New preset
        </button>
      </div>
      <div role="status">
        {resource.status === "loading" && <p className="muted">Loading the presets…</p>}
        {resource.status === "failed" && <ErrorNotice error={resource.error} alert={false} />}
      </div>
      {resource.status === "ready" && (
        <>
          {resource.value[0].items.length === 0 ? (
            <p className="muted">This project has no preset.</p>
          ) : (
            <ul className="preset-list" aria-label="Presets">
              {resource.value[0].items.map((p) => (
                <PresetItem
                  key={p.name}
                  preset={p}
                  onEdit={() => setEditing(p)}
                  onRemove={() => setRemoving(p)}
                />
              ))}
            </ul>
          )}
          <p className="muted preset-foot">
            {plural(resource.value[0].items.length, "preset", "presets")}.
            {noneText(resource.value[0].items, resource.value[2])}{" "}
            {git
              ? "Changes are kept with the clone, over the repository's files."
              : "Changes are written to the project's folder."}
          </p>
          {editing !== undefined && (
            <PresetDialog
              client={client}
              project={project}
              preset={editing === "new" ? undefined : editing}
              parameters={resource.value[1].items}
              onClose={() => setEditing(undefined)}
              onSaved={saved}
            />
          )}
          {removing !== undefined && (
            <RemovePresetDialog
              client={client}
              project={project}
              preset={removing}
              onClose={() => setRemoving(undefined)}
              onRemoved={saved}
            />
          )}
        </>
      )}
    </section>
  );
}
