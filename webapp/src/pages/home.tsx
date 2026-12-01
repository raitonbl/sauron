import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Execution } from "../api/types";
import { ConnectionBanner } from "../components/connection-banner";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { Logo } from "../components/logo";
import { useLive } from "../hooks/use-live";
import { useNow } from "../hooks/use-now";
import { homeHeading } from "../lib/execution";
import { isFinished } from "../state/execution";
import { applyHomeEvent, type HomeState, homeState, withTag } from "../state/home";
import { ExecutionCard } from "./execution-card";
import { ReportDialog } from "./report-dialog";
import { StopDialog } from "./stop-dialog";

interface HomeProps {
  client: ApiClient;
  // The tag the address filters by.
  tag?: string;
}

export function Home({ client, tag }: HomeProps): JSX.Element {
  const live = useLive<HomeState>("home", {
    url: "/api/v1/event",
    load: async () => {
      const listed = await client.listExecutions();
      return { state: homeState(listed.items), eventId: listed.eventId };
    },
    apply: applyHomeEvent,
  });
  const executions: readonly Execution[] = "state" in live ? live.state : [];
  const now = useNow(live.status === "live" && executions.some((e) => !isFinished(e.state)));
  const [stopId, setStopId] = useState<string>();
  const [removeError, setRemoveError] = useState<unknown>();
  // Derived from the live list, so the dialog shows the current counts and leaves with the row.
  const stopping = executions.find((e) => e.id === stopId);
  const [reportId, setReportId] = useState<string>();
  const reporting = executions.find((e) => e.id === reportId);

  // The row leaves on ExecutionDeleteEvent, not here.
  const remove = (id: string): void => {
    setRemoveError(undefined);
    client.deleteExecution(id).catch(setRemoveError);
  };

  const heading = homeHeading(executions);
  const shown = withTag(executions, tag);
  return (
    <div className="home">
      <ConnectionBanner live={live} />
      {"state" in live && (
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
            <Link to={{ page: "new" }} className="button button-primary">
              <Icon name="plus" />
              New
            </Link>
          </section>
          <section className="home-executions" aria-labelledby="home-executions-title">
            <h2 id="home-executions-title" className="home-section-title">
              Executions
            </h2>
            {tag !== undefined && (
              <p className="home-filter">
                <Link to={{ page: "home" }} className="chip home-filter-chip">
                  Tag: {tag}
                  <span className="visually-hidden">, clear the filter</span>
                  <Icon name="close" size={16} />
                </Link>
              </p>
            )}
            {removeError !== undefined && <ErrorNotice error={removeError} />}
            {shown.length === 0 && tag !== undefined && (
              <p className="muted">No execution has the tag {tag}.</p>
            )}
            <div className="execution-grid">
              {shown.map((e) => (
                <ExecutionCard
                  key={e.id}
                  execution={e}
                  now={now}
                  onStop={() => setStopId(e.id)}
                  onRemove={() => remove(e.id)}
                  onReport={() => setReportId(e.id)}
                />
              ))}
            </div>
          </section>
        </>
      )}
      {reporting !== undefined && (
        <ReportDialog execution={reporting} onClose={() => setReportId(undefined)} />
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
