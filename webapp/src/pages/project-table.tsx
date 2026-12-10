import type { JSX } from "react";
import type { ProjectItem } from "../api/types";
import { DataTable, type DataTableColumn } from "../components/data-table";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import { TagList } from "../components/tag-list";
import { displayName } from "../lib/execution";
import { ago, plural } from "../lib/format";
import { sourceText } from "../lib/project";
import type { Route } from "../lib/route";
import { isFinished } from "../state/execution";

interface ProjectTableProps {
  projects: readonly ProjectItem[];
  now: number;
}

const pageOf = (project: ProjectItem): Route => ({
  page: "project",
  name: project.name,
  tab: "executions",
});

function lastExecution(project: ProjectItem, now: number): JSX.Element | null {
  const latest = project.latestExecution;
  if (latest === undefined) {
    // Executions are kept but the latest is not known: nothing is said rather than "never run".
    return (project.numberOfExecutions ?? 0) > 0 ? null : (
      <span className="badge">
        <Icon name="clock" size={12} />
        NEVER RUN
      </span>
    );
  }
  return (
    <span className="project-latest">
      <StateBadge state={latest.state} />
      <span className="project-latest-text">
        {displayName(latest)},{" "}
        {isFinished(latest.state)
          ? ago(latest.completionDate ?? latest.creationDate, now)
          : "running now"}
      </span>
    </span>
  );
}

export function ProjectTable({ projects, now }: ProjectTableProps): JSX.Element {
  const columns: readonly DataTableColumn<ProjectItem>[] = [
    {
      head: "Project",
      cell: (p) => (
        <>
          <span className="project-name">
            <Link to={pageOf(p)} className="project-name-link">
              {p.name}
            </Link>
            <span className="kind-badge">
              <Icon name={p.kind === "git" ? "branch" : "folder"} size={11} />
              {p.kind.toUpperCase()}
            </span>
          </span>
          {p.description !== undefined && (
            <span className="project-description">{p.description}</span>
          )}
        </>
      ),
    },
    { head: "Tags", cell: (p) => <TagList tags={p.tags} /> },
    { head: "Source", cell: (p) => <span className="project-source">{sourceText(p)}</span> },
    { head: "Last execution", cell: (p) => lastExecution(p, now) },
    {
      head: "Executions",
      cell: (p) => {
        const kept = p.numberOfExecutions ?? 0;
        return (
          <span className="project-kept">
            {kept === 0 ? "No execution yet" : plural(kept, "execution", "executions")}
          </span>
        );
      },
    },
  ];
  return (
    <div className="project-table">
      <DataTable
        caption="Projects"
        columns={columns}
        rows={projects}
        rowKey={(p) => p.name}
        actions={(p) => (
          <Link to={pageOf(p)} className="icon-button" ariaLabel={`Open ${p.name}`}>
            <Icon name="arrow" size={15} />
          </Link>
        )}
      />
    </div>
  );
}
