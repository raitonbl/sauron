import type { JSX } from "react";
import type { ApiClient } from "../api/client";
import type { Info } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import type { IconName } from "../components/icon";
import { ReadOnlyBadge } from "../components/read-only-badge";
import { useResource } from "../hooks/use-resource";
import { groupEntries, groupRegistries, withInfo } from "../lib/configuration";
import { ConfigurationCard } from "./configuration-card";

const ICONS: Readonly<Record<string, IconName>> = {
  Repository: "branch",
  Engine: "sliders",
  Scenarios: "clock",
  Commands: "terminal",
  Storage: "folder",
  "Web app": "home",
};

const REGISTRIES = "Package registries";

interface ConfigurationPageProps {
  client: ApiClient;
  info: Info;
}

export function ConfigurationPage({ client, info }: ConfigurationPageProps): JSX.Element {
  const configuration = useResource("configuration", () => client.listConfiguration());
  const sections =
    configuration.status === "ready" ? groupEntries(withInfo(configuration.value.items, info)) : [];
  const registries = sections.find((s) => s.title === REGISTRIES);

  return (
    <section className="read-only-page configuration-page">
      <header className="read-only-heading">
        <div className="read-only-title">
          <h1 className="page-title">Configuration</h1>
          <ReadOnlyBadge />
        </div>
        <p className="page-lead read-only-lead">
          What this Sauron was started with. Every execution uses it, and it stays the same until
          Sauron restarts. Sensitive values are masked.
        </p>
      </header>
      {configuration.status === "failed" && <ErrorNotice error={configuration.error} />}
      <div className="configuration-grid">
        {sections
          .filter((s) => s !== registries)
          .map((section) => (
            <ConfigurationCard key={section.title} section={section} icon={ICONS[section.title]}>
              {section.title === "Scenarios" && (
                <div className="configuration-row">
                  <dt>Most scenarios at once</dt>
                  <dd>
                    <span className="entry-value">{info.maximumConcurrency}</span>
                    <span className="configuration-suffix">, the limit for this machine</span>
                  </dd>
                </div>
              )}
            </ConfigurationCard>
          ))}
      </div>
      {registries !== undefined && (
        <section aria-labelledby="registries-title" className="registries">
          <div className="registries-heading">
            <h2 id="registries-title" className="registries-title">
              {REGISTRIES}
            </h2>
            <p className="registries-lead">Where scenarios pull packages and images from.</p>
          </div>
          <div className="configuration-grid">
            {groupRegistries(registries.rows).map((registry) => (
              <ConfigurationCard
                key={registry.title}
                section={registry}
                icon="package"
                heading="h3"
                className="registry-card"
              />
            ))}
          </div>
        </section>
      )}
    </section>
  );
}
