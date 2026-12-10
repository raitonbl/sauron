import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import { smallestEventId, stateOf } from "../api/stream";
import type { Info } from "../api/types";
import { Button } from "../components/button";
import { ConnectionBanner } from "../components/connection-banner";
import { EmptyState } from "../components/empty-state";
import { FilterInput } from "../components/filter-input";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { Logo } from "../components/logo";
import { Pager } from "../components/pager";
import { useLive } from "../hooks/use-live";
import { useNow } from "../hooks/use-now";
import { useRoute } from "../hooks/use-route";
import { plural } from "../lib/format";
import { filterProjects, homeHeading } from "../lib/project";
import { applyHome, type HomeView, runningNow, sortedExecutions } from "../state/home";
import { HomeRunningRow } from "./home-running-row";
import { ProjectTable } from "./project-table";
import { StopDialog } from "./stop-dialog";

interface HomeProps {
  client: ApiClient;
  info: Info;
  // The tag a tag's link asks for: it starts as the filter's text.
  tag?: string;
}

const PAGE = 6;

export function Home({ client, info, tag }: HomeProps): JSX.Element {
  const live = useLive<HomeView>("home", {
    url: "/api/v1/event",
    load: async () => {
      const [projects, executions] = await Promise.all([
        client.listProjects(),
        client.listExecutions({ state: ["STARTING", "RUNNING", "CANCELLING"] }),
      ]);
      return {
        state: {
          projects: projects.items,
          executions: sortedExecutions(executions.items),
          removed: [],
        },
        eventId: smallestEventId(projects.eventId, executions.eventId),
      };
    },
    apply: applyHome,
  });
  const { navigate } = useRoute();
  const view = stateOf(live);
  const running = view === undefined ? [] : runningNow(view.executions);
  const now = useNow(live.status === "live" && running.length > 0);
  const [filter, setFilter] = useState({ tag, query: tag ?? "", offset: 0 });
  // A tag's link followed while Home is shown replaces what was typed.
  if (filter.tag !== tag) {
    setFilter({ tag, query: tag ?? "", offset: 0 });
  }
  const [stopId, setStopId] = useState<string>();
  // Derived from the live list, so the dialog shows the current counts and leaves with the row.
  const stopping = running.find((e) => e.id === stopId);

  const total = view?.projects.length ?? 0;
  const projects = view === undefined ? [] : filterProjects(view.projects, filter.query);
  const heading = homeHeading(total, running.length);
  // Without a tag in the address there is nowhere to go; with one, leaving it empties the box.
  const clearFilter = (): void =>
    tag === undefined ? setFilter({ tag, query: "", offset: 0 }) : navigate({ page: "home" });
  return (
    <div className="page">
      <ConnectionBanner live={live} />
      {view !== undefined && (
        <>
          <section className="home-hero">
            <Logo
              size={64}
              className="home-logo"
              alt="Sauron icon: a molten-gold eye inside a circuit ring"
            />
            <div className="home-hero-text">
              <h1 className="hero-title">{heading.title}</h1>
              <p className="home-lead">{heading.line}</p>
            </div>
            <Link to={{ page: "add-project" }} className="button button-primary">
              <Icon name="plus" size={15} />
              Add project
            </Link>
          </section>
          {running.length > 0 && (
            <section className="home-section" aria-labelledby="home-running-title">
              <h2 id="home-running-title" className="home-section-title">
                Running now
              </h2>
              {running.map((e) => (
                <HomeRunningRow key={e.id} execution={e} now={now} onStop={() => setStopId(e.id)} />
              ))}
            </section>
          )}
          <section className="home-section" aria-labelledby="home-projects-title">
            <div className="home-section-head">
              <div>
                <h2 id="home-projects-title" className="home-section-title">
                  Projects
                </h2>
                {total > 0 && (
                  <p className="home-section-lead">
                    Every project in Sauron's home is listed. Git projects are added here.
                  </p>
                )}
              </div>
              {total > 0 && (
                <FilterInput
                  label="Filter projects"
                  value={filter.query}
                  onChange={(query) => setFilter({ tag, query, offset: 0 })}
                  placeholder="name or tag"
                />
              )}
            </div>
            {total === 0 && (
              <EmptyState icon="folder" title="Nothing to list">
                Put a folder with an index file in <code>{info.home}</code>, or add a project from a
                Git repository with the button above.
              </EmptyState>
            )}
            {total > 0 && projects.length === 0 && (
              <EmptyState icon="search" title={`No project matches "${filter.query.trim()}"`}>
                Check the spelling, or clear the filter to see all{" "}
                {plural(total, "project", "projects")}.
                <span className="home-empty-action">
                  <Button onClick={clearFilter}>Clear filter</Button>
                </span>
              </EmptyState>
            )}
            {projects.length > 0 && (
              <ProjectTable
                projects={projects.slice(filter.offset, filter.offset + PAGE)}
                now={now}
              />
            )}
            {projects.length > PAGE && (
              <Pager
                label="Projects"
                offset={filter.offset}
                limit={PAGE}
                total={projects.length}
                onChange={(offset) => setFilter({ ...filter, offset })}
              />
            )}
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
