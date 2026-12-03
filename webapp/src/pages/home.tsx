import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import { smallestEventId } from "../api/stream";
import { ConnectionBanner } from "../components/connection-banner";
import { FilterInput } from "../components/filter-input";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { Logo } from "../components/logo";
import { useLive } from "../hooks/use-live";
import { useNow } from "../hooks/use-now";
import { filterProjects, homeHeading } from "../lib/project";
import { applyHome, type HomeView, homeState, projectCard, runningNow } from "../state/home";
import { ExecutionCard } from "./execution-card";
import { ProjectCard } from "./project-card";
import { StopDialog } from "./stop-dialog";

interface HomeProps {
  client: ApiClient;
  // The tag the address filters the projects by.
  tag?: string;
}

export function Home({ client, tag }: HomeProps): JSX.Element {
  const live = useLive<HomeView>("home", {
    url: "/api/v1/event",
    load: async () => {
      const [projects, executions] = await Promise.all([
        client.listProjects(),
        client.listExecutions(),
      ]);
      return {
        state: { projects: projects.items, executions: homeState(executions.items) },
        eventId: smallestEventId(projects.eventId, executions.eventId),
      };
    },
    apply: applyHome,
  });
  const view = "state" in live ? live.state : undefined;
  const running = view === undefined ? [] : runningNow(view.executions);
  const now = useNow(live.status === "live" && running.length > 0);
  const [query, setQuery] = useState("");
  const [stopId, setStopId] = useState<string>();
  // Derived from the live list, so the dialog shows the current counts and leaves with the row.
  const stopping = running.find((e) => e.id === stopId);

  const projects = view === undefined ? [] : filterProjects(view.projects, query, tag);
  const heading = homeHeading(view?.projects.length ?? 0, running.length);
  return (
    <div className="home">
      <ConnectionBanner live={live} />
      {view !== undefined && (
        <>
          <section className="home-hero">
            <Logo
              size={112}
              className="home-logo"
              alt="Sauron icon: a molten-gold eye inside a circuit ring"
            />
            <div className="home-hero-text">
              <h1 className="page-title">{heading.title}</h1>
              <p className="home-lead">{heading.line}</p>
            </div>
            <Link to={{ page: "add-project" }} className="button button-primary">
              <Icon name="plus" />
              Add project
            </Link>
          </section>
          {running.length > 0 && (
            <section className="home-executions" aria-labelledby="home-running-title">
              <h2 id="home-running-title" className="home-section-title">
                Running now
              </h2>
              <div className="execution-grid">
                {running.map((e) => (
                  <ExecutionCard
                    key={e.id}
                    execution={e}
                    now={now}
                    showProject
                    onStop={() => setStopId(e.id)}
                  />
                ))}
              </div>
            </section>
          )}
          <section className="home-executions" aria-labelledby="home-projects-title">
            <h2 id="home-projects-title" className="home-section-title">
              Projects
            </h2>
            <p className="muted">
              Every project in Sauron's home is listed. Git projects are added here.
            </p>
            {tag !== undefined && (
              <p className="home-filter">
                <Link to={{ page: "home" }} className="chip home-filter-chip">
                  Tag: {tag}
                  <span className="visually-hidden">, clear the filter</span>
                  <Icon name="close" size={16} />
                </Link>
              </p>
            )}
            <FilterInput
              label="Filter projects"
              value={query}
              onChange={setQuery}
              placeholder="name or description"
            />
            {projects.length === 0 && view.projects.length > 0 && (
              <p className="muted">No project matches.</p>
            )}
            <div className="execution-grid">
              {projects.map((p) => (
                <ProjectCard
                  key={p.name}
                  project={p}
                  card={projectCard(p.name, view.executions)}
                  now={now}
                />
              ))}
            </div>
          </section>
        </>
      )}
      {stopping !== undefined && (
        <StopDialog
          execution={stopping}
          onClose={() => setStopId(undefined)}
          onStop={async () => {
            await client.cancelExecution(stopping.id);
          }}
        />
      )}
    </div>
  );
}
