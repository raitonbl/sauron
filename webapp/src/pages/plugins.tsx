import { type JSX, useState } from "react";
import type { ApiClient } from "../api/client";
import { ErrorNotice } from "../components/error-notice";
import { FilterInput } from "../components/filter-input";
import { useResource } from "../hooks/use-resource";
import { selectPlugins } from "../lib/configuration";
import { plural } from "../lib/format";
import { PluginCard } from "./plugin-card";

interface PluginsPageProps {
  client: ApiClient;
}

export function PluginsPage({ client }: PluginsPageProps): JSX.Element {
  const plugins = useResource("plugins", () => client.listPlugins());
  const [query, setQuery] = useState("");
  const shown = plugins.status === "ready" ? selectPlugins(plugins.value.items, query) : [];

  return (
    <section className="read-only-page">
      <header className="read-only-heading">
        <div className="read-only-title">
          <h1 className="page-title">Plugins</h1>
          <span className="read-only-badge">READ ONLY</span>
        </div>
        <p className="muted">
          The plugins this Sauron loaded when it started. Open one to see its settings.
        </p>
      </header>
      {plugins.status === "failed" && <ErrorNotice error={plugins.error} />}
      {plugins.status === "ready" && (
        <>
          <div className="plugins-toolbar">
            <p className="plugins-count muted" aria-live="polite">
              {plural(shown.length, "plugin", "plugins")}
            </p>
            <FilterInput label="Filter plugins" value={query} onChange={setQuery} />
          </div>
          <ul className="plugin-list">
            {shown.map((p) => (
              <PluginCard key={p.id} plugin={p} />
            ))}
          </ul>
        </>
      )}
    </section>
  );
}
