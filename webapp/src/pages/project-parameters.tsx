import type { JSX } from "react";
import type { ApiClient } from "../api/client";
import type { Project } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { useResource } from "../hooks/use-resource";
import { plural } from "../lib/format";

interface ProjectParametersProps {
  client: ApiClient;
  project: Project;
}

export function ProjectParameters({ client, project }: ProjectParametersProps): JSX.Element {
  const parameters = useResource(`parameters:${project.name}`, () =>
    client.listProjectParameters(project.name),
  );
  return (
    <section className="project-panel" aria-labelledby="parameters-title">
      <div className="project-panel-head">
        <h2 id="parameters-title" className="project-panel-title">
          Parameters
        </h2>
        <p className="muted project-panel-lead">
          Defined in the index. Shared values come from the values file and fill in a new execution.
          Nothing here is a secret.
        </p>
      </div>
      <div role="status">
        {parameters.status === "loading" && <p className="muted">Loading the parameters…</p>}
        {parameters.status === "failed" && <ErrorNotice error={parameters.error} alert={false} />}
      </div>
      {parameters.status === "ready" && parameters.value.items.length === 0 && (
        <p className="muted">No scenario of this project uses a parameter.</p>
      )}
      {parameters.status === "ready" && parameters.value.items.length > 0 && (
        <table className="project-parameters">
          <thead>
            <tr>
              <th scope="col" className="project-cell project-cell-head">
                Name
              </th>
              <th scope="col" className="project-cell project-cell-head">
                Description
              </th>
              <th scope="col" className="project-cell project-cell-head">
                Shared value
              </th>
            </tr>
          </thead>
          <tbody>
            {parameters.value.items.map((p) => (
              <tr key={p.name}>
                <th scope="row" className="project-cell project-cell-name wizard-mono">
                  {p.name}
                </th>
                <td className="project-cell">
                  {p.description}
                  <span className="muted project-parameter-used">
                    {p.description === undefined ? "" : " "}
                    Used in {plural(p.numberOfScenarios, "scenario", "scenarios")}.
                  </span>
                </td>
                <td className="project-cell">
                  {p.value === undefined ? (
                    <span className="muted">No shared value. Asked for at each execution.</span>
                  ) : (
                    <span className="wizard-mono">{p.value}</span>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <CustomTypes client={client} project={project} />
    </section>
  );
}

function CustomTypes({ client, project }: ProjectParametersProps): JSX.Element {
  const resource = useResource(`types:${project.name}`, () =>
    client.listProjectTypes(project.name),
  );
  const types = resource.status === "ready" ? resource.value.items : [];
  return (
    <section className="project-panel" aria-labelledby="types-title">
      <div className="project-panel-head">
        <h3 id="types-title" className="project-panel-title">
          Custom types
        </h3>
        <p className="muted project-panel-lead">
          Defined in the index. A type here wins over the configuration's type of the same name.
        </p>
      </div>
      <div role="status">
        {resource.status === "loading" && <p className="muted">Loading the custom types…</p>}
        {resource.status === "failed" && <ErrorNotice error={resource.error} alert={false} />}
      </div>
      {resource.status === "ready" && types.length === 0 && (
        <p className="muted">This project's index defines no custom type.</p>
      )}
      {types.length > 0 && (
        <table className="project-parameters">
          <thead>
            <tr>
              <th scope="col" className="project-cell project-cell-head">
                Name
              </th>
              <th scope="col" className="project-cell project-cell-head">
                Description
              </th>
              <th scope="col" className="project-cell project-cell-head">
                Schema
              </th>
            </tr>
          </thead>
          <tbody>
            {types.map((t) => (
              <tr key={t.name}>
                <th scope="row" className="project-cell project-cell-name wizard-mono">
                  {t.name}
                </th>
                <td className="project-cell">
                  {t.description}
                  {t.examples !== undefined && t.examples.length > 0 && (
                    <span className="muted project-parameter-used">
                      {t.description === undefined ? "" : " "}
                      Examples: {t.examples.join(", ")}.
                    </span>
                  )}
                </td>
                <td className="project-cell wizard-mono">{JSON.stringify(t.schema)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
