import type { JSX } from "react";
import type { ApiClient } from "../api/client";
import type { Info } from "../api/types";
import { EntryValue } from "../components/entry-value";
import { ErrorNotice } from "../components/error-notice";
import { useResource } from "../hooks/use-resource";
import { groupEntries } from "../lib/configuration";

interface ConfigurationPageProps {
  client: ApiClient;
  info: Info;
}

export function ConfigurationPage({ client, info }: ConfigurationPageProps): JSX.Element {
  const configuration = useResource("configuration", () => client.listConfiguration());
  const sections = configuration.status === "ready" ? groupEntries(configuration.value.items) : [];

  return (
    <section className="read-only-page">
      <header className="read-only-heading">
        <div className="read-only-title">
          <h1 className="page-title">Configuration</h1>
          <span className="read-only-badge">READ ONLY</span>
        </div>
        <p className="muted">
          What this Sauron was started with. Every execution uses it, and it stays the same until
          Sauron restarts. Sensitive values are masked.
        </p>
      </header>
      {configuration.status === "failed" && <ErrorNotice error={configuration.error} />}
      <div className="configuration-grid">
        {sections.map((section) => (
          <section key={section.title} className="configuration-card">
            <h2 className="configuration-card-title">{section.title}</h2>
            <dl className="configuration-rows">
              {section.rows.map((row) => (
                <div key={row.key} className="configuration-row">
                  <dt>{row.label}</dt>
                  <dd>
                    <EntryValue entry={row.entry} />
                    {row.key === "execution.commands.environment" && (
                      <p className="configuration-note muted">
                        Names only. Their values are never shown.
                      </p>
                    )}
                  </dd>
                </div>
              ))}
              {section.title === "Scenarios" && (
                <div className="configuration-row">
                  <dt>Most scenarios at once</dt>
                  <dd>{`${info.maximumConcurrency}, the limit for this machine`}</dd>
                </div>
              )}
            </dl>
          </section>
        ))}
      </div>
    </section>
  );
}
