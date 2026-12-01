import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Execution, Info } from "../api/types";
import { ConnectionBanner } from "../components/connection-banner";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { Logo } from "../components/logo";
import { useLive } from "../hooks/use-live";
import { useNow } from "../hooks/use-now";
import { useRoute } from "../hooks/use-route";
import { homeHeading } from "../lib/execution";
import { isFinished } from "../state/execution";
import { applyHomeEvent, type HomeState, homeState } from "../state/home";
import { ExecutionCard } from "./execution-card";
import { NewExecutionDialog } from "./new-execution-dialog";
import { ReportDialog } from "./report-dialog";
import { StopDialog } from "./stop-dialog";

interface HomeProps {
  client: ApiClient;
  info: Info;
}

export function Home({ client, info }: HomeProps): JSX.Element {
  const { navigate } = useRoute();
  const [creating, setCreating] = useState(false);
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
            <button
              type="button"
              className="button button-primary"
              onClick={() => setCreating(true)}
            >
              <Icon name="plus" />
              New
            </button>
          </section>
          <section className="home-executions" aria-labelledby="home-executions-title">
            <h2 id="home-executions-title" className="home-section-title">
              Executions
            </h2>
            {removeError !== undefined && <ErrorNotice error={removeError} />}
            <div className="execution-grid">
              {executions.map((e) => (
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
      {creating && (
        <NewExecutionDialog
          client={client}
          info={info}
          onClose={() => setCreating(false)}
          navigate={navigate}
        />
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
