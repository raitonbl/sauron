import { type JSX, useId, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Vocabulary } from "../api/types";
import { ErrorNotice } from "../components/error-notice";
import { FilterInput } from "../components/filter-input";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { useResource } from "../hooks/use-resource";
import {
  type ProjectTypeRow,
  selectProjectTypes,
  selectTypes,
  typesCountText,
} from "../lib/vocabulary";
import { VocabularyFrame } from "./vocabulary-frame";

interface VocabularyTypesPageProps {
  client: ApiClient;
}

interface ProjectTypes {
  rows: ProjectTypeRow[];
  // The projects whose index file could not be read.
  unread: string[];
}

// shortcut: one request a project, as the API has no list of every project's types; replace it
// with that list when the API gains one.
async function loadProjectTypes(client: ApiClient): Promise<ProjectTypes> {
  const { items } = await client.listProjects();
  const answers = await Promise.allSettled(items.map((p) => client.listProjectTypes(p.name)));
  const out: ProjectTypes = { rows: [], unread: [] };
  items.forEach(({ name: project }, i) => {
    const answer = answers[i];
    if (answer?.status === "fulfilled") {
      out.rows.push(...answer.value.items.map((type) => ({ project, type })));
    } else {
      out.unread.push(project);
    }
  });
  return out;
}

export function VocabularyTypesPage({ client }: VocabularyTypesPageProps): JSX.Element {
  const [query, setQuery] = useState("");
  const [project, setProject] = useState<string>();
  const projectTypes = useResource("project-types", () => loadProjectTypes(client));
  const dynamicId = useId();
  const projectTypesId = useId();
  const projectId = useId();

  const filters = (): JSX.Element => (
    <div className="vocabulary-filters vocabulary-filters-types">
      <FilterInput
        label="Search"
        value={query}
        onChange={setQuery}
        placeholder="status, table"
        grow
      />
    </div>
  );

  const typesOf = (vocabulary: Vocabulary): JSX.Element => {
    const shown = selectTypes(vocabulary.spec.types, query);
    const { rows, unread } =
      projectTypes.status === "ready" ? projectTypes.value : { rows: [], unread: [] };
    const ofProjects = selectProjectTypes(rows, { project, query });
    return (
      <>
        <p className="vocabulary-count muted" aria-live="polite">
          {typesCountText(shown, ofProjects.length)}
        </p>
        <ul className="vocabulary-types">
          {shown.map((t) => (
            <li key={t.name} className="vocabulary-type">
              <span className="vocabulary-type-name">
                <code className="sentence-placeholder">{`{${t.name}}`}</code>
              </span>
              <span className="vocabulary-type-description">{t.description}</span>
              <span className="vocabulary-type-examples">
                {t.examples.map((e) => (
                  <code key={e} className="vocabulary-example">
                    {e}
                  </code>
                ))}
              </span>
            </li>
          ))}
        </ul>
        {projectTypes.status === "failed" && <ErrorNotice error={projectTypes.error} />}
        {rows.length + unread.length > 0 && (
          <section className="project-types" aria-labelledby={projectTypesId}>
            <div className="project-types-head">
              <div>
                <h2 id={projectTypesId} className="vocabulary-section-title">
                  Project types
                </h2>
                <p className="project-types-lead">
                  Added by a project in its index file. Only that project's scenarios can use them.
                </p>
              </div>
              <div className="field">
                <label htmlFor={projectId} className="field-label">
                  Project
                </label>
                <select
                  id={projectId}
                  className="input"
                  value={project ?? ""}
                  onChange={(e) => setProject(e.target.value === "" ? undefined : e.target.value)}
                >
                  <option value="">All projects</option>
                  {[...new Set(rows.map((r) => r.project))].map((name) => (
                    <option key={name} value={name}>
                      {name}
                    </option>
                  ))}
                </select>
              </div>
            </div>
            {unread.length > 0 && (
              <p className="project-types-lead">
                The index file of {unread.join(", ")} could not be read, so{" "}
                {unread.length === 1 ? "its types are" : "their types are"} not listed.
              </p>
            )}
            <ul className="vocabulary-types">
              {ofProjects.map(({ project: name, type }) => (
                <li key={`${name}:${type.name}`} className="vocabulary-type">
                  <span className="vocabulary-type-name">
                    <code className="sentence-placeholder">{`{${type.name}}`}</code>
                  </span>
                  <span className="vocabulary-type-description">
                    {type.description}
                    <Link
                      to={{ page: "project", name, tab: "parameters" }}
                      className="project-type-link"
                    >
                      <Icon name="folder" size={14} />
                      {name}
                    </Link>
                  </span>
                  <span className="vocabulary-type-examples">
                    {(type.examples ?? type.schema.enum?.map(String) ?? []).map((e) => (
                      <code key={e} className="vocabulary-example">
                        {e}
                      </code>
                    ))}
                  </span>
                </li>
              ))}
            </ul>
          </section>
        )}
        <section className="vocabulary-dynamic" aria-labelledby={dynamicId}>
          <h2 id={dynamicId} className="vocabulary-section-title">
            Dynamic values, usable in any text
          </h2>
          <dl className="vocabulary-dynamic-values">
            {vocabulary.spec.dynamicValues.map((d) => (
              <div key={d.path}>
                <dt>
                  <code className="sentence-placeholder">{d.path}</code>
                </dt>
                <dd>{d.description}</dd>
              </div>
            ))}
          </dl>
        </section>
      </>
    );
  };

  return <VocabularyFrame client={client} tab="types" filters={filters} render={typesOf} />;
}
