import { type JSX, useId } from "react";
import type { RepositoryFolder } from "../api/types";
import { Field } from "../components/field";
import { plural } from "../lib/format";
import { folderLabel } from "../lib/project";

export interface ProjectDetails {
  name: string;
  description: string;
  // As typed: separated by commas.
  tags: string;
}

interface AddProjectDetailsProps {
  // The project folder picked.
  folder: RepositoryFolder;
  details: ProjectDetails;
  onChange: (details: ProjectDetails) => void;
  // The API's refusals, by field.
  errors: Readonly<Record<string, string[]>>;
}

// The side card: what the folder's index says, to change before the add, and what the folder holds.
export function AddProjectDetails({
  folder,
  details,
  onChange,
  errors,
}: AddProjectDetailsProps): JSX.Element {
  const titleId = useId();
  const index =
    folder.indexFile === undefined
      ? "the index"
      : [folder.path, folder.indexFile].filter((part) => part !== "").join("/");
  const features = [
    plural(folder.numberOfFeatures, "file", "files"),
    ...(folder.numberOfScenarios === undefined
      ? []
      : [plural(folder.numberOfScenarios, "scenario", "scenarios")]),
  ].join(", ");
  const facts = [
    ["Features", features],
    ["Parameters", `${folder.numberOfParameters ?? 0} defined`],
    ["Custom types", `${folder.numberOfTypes ?? 0} defined`],
    ["Values file", folder.valuesFile ?? "None"],
  ] as const;
  return (
    <aside className="add-details" aria-labelledby={titleId}>
      <h3 id={titleId}>{folder.name ?? folderLabel(folder.path)}</h3>
      <p className="field-hint">
        Filled in from {index}. Change them before adding: the name cannot change later.
      </p>
      <Field
        label="Name"
        required
        hint="Unique in Sauron. The project's folder in its home."
        errors={errors.name}
        input={(props) => (
          <input
            {...props}
            type="text"
            className="input"
            required
            autoComplete="off"
            value={details.name}
            onChange={(e) => onChange({ ...details, name: e.target.value })}
          />
        )}
      />
      <Field
        label="Description"
        errors={errors.description}
        input={(props) => (
          <input
            {...props}
            type="text"
            className="input"
            autoComplete="off"
            value={details.description}
            onChange={(e) => onChange({ ...details, description: e.target.value })}
          />
        )}
      />
      <Field
        label="Tags"
        hint="Separated by commas."
        errors={errors.tags}
        input={(props) => (
          <input
            {...props}
            type="text"
            className="input input-mono"
            autoComplete="off"
            value={details.tags}
            onChange={(e) => onChange({ ...details, tags: e.target.value })}
          />
        )}
      />
      <dl className="add-facts">
        {facts.map(([term, detail]) => (
          <div key={term} className="add-fact">
            <dt className="muted">{term}</dt>
            <dd>{detail}</dd>
          </div>
        ))}
      </dl>
    </aside>
  );
}
