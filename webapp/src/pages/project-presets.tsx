import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Preset, Project } from "../api/types";
import { Banner } from "../components/banner";
import { Button } from "../components/button";
import { EmptyState } from "../components/empty-state";
import { ErrorNotice } from "../components/error-notice";
import { FilterInput } from "../components/filter-input";
import { Pager } from "../components/pager";
import { useResource } from "../hooks/use-resource";
import { plural } from "../lib/format";
import { filterPresets } from "../lib/preset";
import { PRESET_TAG } from "../lib/scenario";
import { PresetDialog } from "./preset-dialog";
import { PresetItem } from "./preset-item";
import { RemovePresetDialog } from "./remove-preset-dialog";

interface ProjectPresetsProps {
  client: ApiClient;
  project: Project;
}

// Past this many presets the list is filtered and paged.
const PAGE = 8;

// The footer's count of the scenarios no preset names; nothing when the server gave no total.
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
  // The write that just landed, told at the top of the list.
  const [done, setDone] = useState<{ name: string; verb: "saved" | "removed" }>();
  const [query, setQuery] = useState("");
  const [offset, setOffset] = useState(0);
  // Every preset is read: a project's are few, so they are filtered and paged here.
  const resource = useResource(`presets:${project.name}:${reads}`, () =>
    Promise.all([client.listPresets(project.name), client.listProjectParameters(project.name)]),
  );
  const written = (name: string, verb: "saved" | "removed"): void => {
    setEditing(undefined);
    setRemoving(undefined);
    setDone({ name, verb });
    setReads((n) => n + 1);
  };
  const all = resource.status === "ready" ? resource.value[0].items : [];
  const paged = all.length > PAGE;
  const matching = filterPresets(all, paged ? query : "");
  // A removal may leave the page past the end.
  const start = offset < matching.length ? offset : 0;
  const where =
    project.kind === "git"
      ? "Changes are kept with the clone, over the repository's files."
      : "Changes are written to the project's folder.";
  return (
    <section className="params-panel" aria-labelledby="presets-title">
      {done !== undefined && (
        <Banner kind="success" onDismiss={() => setDone(undefined)}>
          Preset <span className="params-mono">{done.name}</span> {done.verb}.
        </Banner>
      )}
      <div className="params-head">
        <div className="params-head-text">
          <h2 id="presets-title" className="params-title">
            Presets
          </h2>
          <p className="params-lead">
            A preset is a named set of parameter values. A scenario tagged{" "}
            <span className="params-mono">{PRESET_TAG}&lt;name&gt;</span> runs with that preset's
            values; a parameter the preset leaves empty takes the shared value. Nothing here is a
            secret.
          </p>
        </div>
        <div className="presets-tools">
          {paged && (
            <FilterInput
              label="Filter presets"
              placeholder="name or parameter"
              value={query}
              onChange={(q) => {
                setQuery(q);
                setOffset(0);
              }}
            />
          )}
          <Button
            icon="plus"
            disabled={resource.status !== "ready"}
            onClick={() => setEditing("new")}
          >
            New preset
          </Button>
        </div>
      </div>
      <div role="status">
        {resource.status === "loading" && <p className="muted">Loading the presets…</p>}
        {resource.status === "failed" && <ErrorNotice error={resource.error} alert={false} />}
      </div>
      {resource.status === "ready" && all.length === 0 && (
        <EmptyState icon="sliders" title="No presets">
          Every scenario runs with the shared values. Add a preset to give some scenarios other
          values.
        </EmptyState>
      )}
      {resource.status === "ready" && all.length > 0 && (
        <>
          {matching.length === 0 ? (
            <p className="muted">No preset has "{query.trim()}" in its name or its parameters.</p>
          ) : (
            <ul className="presets-list" aria-label="Presets">
              {matching.slice(start, start + PAGE).map((p) => (
                <PresetItem
                  key={p.name}
                  preset={p}
                  onEdit={() => setEditing(p)}
                  onRemove={() => setRemoving(p)}
                />
              ))}
            </ul>
          )}
          <div className="presets-foot">
            <p className="presets-foot-text">
              {matching.length === all.length
                ? `${plural(all.length, "preset", "presets")}.`
                : `${matching.length} of the ${all.length} presets shown.`}
              {paged ? "" : noneText(all, resource.value[0].scenarioCount)} {where}
            </p>
            {matching.length > PAGE && (
              <Pager
                label="Presets"
                offset={start}
                limit={PAGE}
                total={matching.length}
                onChange={setOffset}
              />
            )}
          </div>
        </>
      )}
      {resource.status === "ready" && editing !== undefined && (
        <PresetDialog
          client={client}
          project={project}
          preset={editing === "new" ? undefined : editing}
          parameters={resource.value[1].items}
          taken={all.filter((p) => p !== editing).map((p) => p.name)}
          onClose={() => setEditing(undefined)}
          onSaved={(p) => written(p.name, "saved")}
        />
      )}
      {removing !== undefined && (
        <RemovePresetDialog
          client={client}
          project={project}
          preset={removing}
          onClose={() => setRemoving(undefined)}
          onRemoved={() => written(removing.name, "removed")}
        />
      )}
    </section>
  );
}
