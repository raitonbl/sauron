import { type JSX, useMemo, useState } from "react";
import { type ApiClient, createApiClient } from "./api/client";
import type { Info } from "./api/types";
import { AppShell } from "./components/app-shell";
import { useResource } from "./hooks/use-resource";
import { useRoute } from "./hooks/use-route";
import type { Route } from "./lib/route";
import { AddProjectPage } from "./pages/add-project";
import { ConfigurationPage } from "./pages/configuration";
import { ExecutionLive } from "./pages/execution-live";
import { FeaturePage } from "./pages/feature";
import { Home } from "./pages/home";
import { Loading } from "./pages/loading";
import { LogsPage } from "./pages/logs";
import { NewExecutionPage } from "./pages/new-execution";
import { NotFound } from "./pages/not-found";
import { PluginsPage } from "./pages/plugins";
import { ProjectPage } from "./pages/project";
import { ScenarioPage } from "./pages/scenario";
import { TracesPage } from "./pages/traces";
import { VocabularyPage } from "./pages/vocabulary";
import { VocabularyTypesPage } from "./pages/vocabulary-types";

interface AppProps {
  client?: ApiClient;
}

// One line per page; each page's task replaces its own line.
function pageOf(route: Route, client: ApiClient, info: Info): JSX.Element {
  switch (route.page) {
    case "home":
      return <Home client={client} info={info} tag={route.tag} />;
    case "add-project":
      return <AddProjectPage client={client} />;
    case "project":
      return <ProjectPage key={route.name} client={client} name={route.name} tab={route.tab} />;
    case "run":
      return (
        <NewExecutionPage
          key={`${route.name}/${route.from ?? ""}`}
          client={client}
          info={info}
          name={route.name}
          from={route.from}
        />
      );
    case "execution":
      return (
        <ExecutionLive key={route.executionId} client={client} executionId={route.executionId} />
      );
    case "feature":
      return (
        <FeaturePage
          key={route.executionId}
          client={client}
          executionId={route.executionId}
          featureId={route.featureId}
        />
      );
    case "scenario":
      return (
        <ScenarioPage
          key={`${route.executionId}/${route.scenarioId}`}
          client={client}
          info={info}
          executionId={route.executionId}
          scenarioId={route.scenarioId}
        />
      );
    case "logs":
      return (
        <LogsPage
          key={`${route.executionId}/${route.scenarioId}`}
          client={client}
          executionId={route.executionId}
          scenarioId={route.scenarioId}
        />
      );
    case "traces":
      return (
        <TracesPage
          key={`${route.executionId}/${route.scenarioId}`}
          client={client}
          executionId={route.executionId}
          scenarioId={route.scenarioId}
        />
      );
    case "vocabulary":
      return <VocabularyPage client={client} />;
    case "vocabulary-types":
      return <VocabularyTypesPage client={client} />;
    case "configuration":
      return <ConfigurationPage client={client} info={info} />;
    case "plugins":
      return <PluginsPage client={client} />;
    case "not-found":
      return <NotFound />;
  }
}

export function App({ client }: AppProps): JSX.Element {
  const api = useMemo(() => client ?? createApiClient(), [client]);
  const [attempt, setAttempt] = useState(0);
  const info = useResource(`info:${attempt}`, () => api.getInfo());
  const { route } = useRoute();

  if (info.status === "loading") {
    return <Loading status={{ kind: "starting" }} />;
  }
  if (info.status === "failed") {
    return <Loading status={{ kind: "unreachable", onRetry: () => setAttempt((n) => n + 1) }} />;
  }
  return (
    <AppShell info={info.value} route={route}>
      {pageOf(route, api, info.value)}
    </AppShell>
  );
}
