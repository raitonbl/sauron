import { type JSX, useId } from "react";
import type { ProjectItem } from "../api/types";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { StateBadge } from "../components/state-badge";
import { TagList } from "../components/tag-list";
import { displayName } from "../lib/execution";
import { ago, plural } from "../lib/format";
import { sourceText } from "../lib/project";
import { isFinished } from "../state/execution";
import type { ProjectCard as Card } from "../state/home";

interface ProjectCardProps {
  project: ProjectItem;
  card: Card;
  now: number;
}

export function ProjectCard({ project, card, now }: ProjectCardProps): JSX.Element {
  const titleId = useId();
  const to = { page: "project", name: project.name, tab: "executions" } as const;
  const { latest } = card;
  return (
    <article aria-labelledby={titleId} className="project-card">
      <div className="execution-card-head">
        <h2 id={titleId} className="execution-card-title">
          <Link to={to} className="card-link">
            {project.name}
          </Link>
        </h2>
        <span className="kind-badge">
          <Icon name={project.kind === "git" ? "branch" : "folder"} size={13} />
          {project.kind.toUpperCase()}
        </span>
      </div>
      {project.description !== undefined && (
        <p className="execution-description">{project.description}</p>
      )}
      <TagList tags={project.tags} />
      <p className="execution-card-path">
        <Icon name={project.kind === "git" ? "branch" : "folder"} size={16} />
        <span>{sourceText(project)}</span>
      </p>
      <p className="project-card-latest">
        {latest === undefined ? (
          <span className="badge badge-never">NEVER RUN</span>
        ) : (
          <>
            <StateBadge state={latest.state} />
            <span>
              {displayName(latest)},{" "}
              {isFinished(latest.state)
                ? ago(latest.completionDate ?? latest.creationDate, now)
                : "running now"}
            </span>
          </>
        )}
      </p>
      <div className="execution-card-actions">
        <Link to={to} className="button">
          <Icon name="arrow" />
          Open
        </Link>
        <span className="muted">
          {card.kept === 0 ? "No execution yet" : plural(card.kept, "execution", "executions")}
        </span>
      </div>
    </article>
  );
}
