import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import { stateOf } from "../api/stream";
import { Breadcrumb } from "../components/breadcrumb";
import { ConnectionBanner } from "../components/connection-banner";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { TagList } from "../components/tag-list";
import { useLive } from "../hooks/use-live";
import { useNow } from "../hooks/use-now";
import { useResource } from "../hooks/use-resource";
import { sourceText } from "../lib/project";
import { PROJECT_TABS, type ProjectTab } from "../lib/route";
import {
  applyExecutionListEvent,
  type ExecutionList,
  runningNow,
  sortedExecutions,
} from "../state/home";
import { ProjectExecutions } from "./project-executions";
import { ProjectFiles } from "./project-files";
import { ProjectParameters } from "./project-parameters";
import { ProjectPresets } from "./project-presets";
import { ProjectSettings } from "./project-settings";

interface ProjectPageProps {
  client: ApiClient;
  name: string;
  tab: ProjectTab;
}

const TAB_LABEL: Readonly<Record<ProjectTab, string>> = {
  executions: "Executions",
  files: "Files",
  parameters: "Parameters",
  presets: "Presets",
  settings: "Settings",
};

export function ProjectPage({ client, name, tab }: ProjectPageProps): JSX.Element {
  // A saved ref reads the project again.
  const [revision, setRevision] = useState(0);
  const project = useResource(`project:${name}:${revision}`, () => client.getProject(name));
  const live = useLive<ExecutionList>(`project-executions:${name}`, {
    url: "/api/v1/event",
    load: async () => {
      const listed = await client.listExecutions({ project: name });
      return { state: sortedExecutions(listed.items), eventId: listed.eventId };
    },
    apply: (state, event) => applyExecutionListEvent(state, event, name),
  });
  const executions: ExecutionList = stateOf(live) ?? [];
  const running = runningNow(executions);
  const now = useNow(live.status === "live" && running.length > 0);
  const crumbs = [{ label: "Home", to: { page: "home" } as const }, { label: name }];

  if (project.status !== "ready") {
    return (
      <div className="project-page">
        <Breadcrumb items={crumbs} />
        <div role="status">
          {project.status === "loading" && <p className="muted">Loading the project…</p>}
          {project.status === "failed" && <ErrorNotice error={project.error} alert={false} />}
        </div>
      </div>
    );
  }
  const p = project.value;
  return (
    <div className="project-page">
      <Breadcrumb items={crumbs} />
      <section className="project-head">
        <div className="project-head-text">
          <div className="project-title">
            <h1 className="page-title">{p.name}</h1>
            <span className="kind-badge">
              <Icon name={p.kind === "git" ? "branch" : "folder"} size={13} />
              {p.kind.toUpperCase()}
            </span>
          </div>
          {p.description !== undefined && <p className="home-lead">{p.description}</p>}
          <TagList tags={p.tags} />
          <p className="execution-card-path">
            <Icon name={p.kind === "git" ? "branch" : "folder"} size={16} />
            <span>{sourceText(p)}</span>
          </p>
        </div>
        <Link to={{ page: "run", name }} className="button button-primary">
          <Icon name="play" />
          Run
        </Link>
      </section>
      <section className="project-tabs-frame">
        <nav aria-label="Project sections" className="project-tabs">
          {PROJECT_TABS.map((t) => (
            <Link
              key={t}
              to={{ page: "project", name, tab: t }}
              className="project-tab"
              current={t === tab ? "page" : undefined}
            >
              {TAB_LABEL[t]}
            </Link>
          ))}
        </nav>
        <div className="project-tab-panel">
          <ConnectionBanner live={live} />
          {tab === "executions" && (
            <ProjectExecutions client={client} project={p} executions={executions} now={now} />
          )}
          {tab === "files" && <ProjectFiles client={client} project={p} />}
          {tab === "parameters" && <ProjectParameters client={client} project={p} />}
          {tab === "presets" && <ProjectPresets client={client} project={p} />}
          {tab === "settings" && (
            <ProjectSettings
              client={client}
              project={p}
              executions={executions}
              onSaved={() => setRevision((r) => r + 1)}
            />
          )}
        </div>
      </section>
    </div>
  );
}
