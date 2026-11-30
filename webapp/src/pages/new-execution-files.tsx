import { type JSX, useState } from "react";
import type { Validation } from "../api/types";
import { FilterInput } from "../components/filter-input";
import { Icon } from "../components/icon";
import {
  featureText,
  filesSummary,
  filterFeatures,
  problemLines,
  problemsHeading,
} from "../state/wizard";

interface NewExecutionFilesProps {
  collection: string;
  validation: Validation;
}

export function NewExecutionFiles({ collection, validation }: NewExecutionFilesProps): JSX.Element {
  const [query, setQuery] = useState("");
  const features = filterFeatures(validation, query);
  const problems = problemLines(validation);
  return (
    <div className="wizard-body">
      <p className="wizard-lead">
        The feature files in{" "}
        <strong className="wizard-path wizard-lead-path" title={collection}>
          <bdi>{collection}</bdi>
        </strong>{" "}
        that will run.
      </p>
      <FilterInput
        label="Filter files"
        value={query}
        onChange={setQuery}
        placeholder="release.feature"
      />
      {/* biome-ignore lint/a11y/noNoninteractiveTabindex: a scrolling region must be reachable by keyboard. */}
      <section className="wizard-files" aria-label="Files that will run" tabIndex={0}>
        <ul>
          {features.map((f) => {
            const failing = (f.problem?.length ?? 0) > 0;
            return (
              <li key={f.path} className="wizard-file">
                <span className="wizard-file-path">
                  <Icon name="file" size={16} />
                  {f.path}
                </span>
                <span
                  className={
                    failing ? "wizard-file-count wizard-file-failing" : "wizard-file-count"
                  }
                >
                  {featureText(f)}
                  <Icon name={failing ? "warning" : "check"} size={16} />
                </span>
              </li>
            );
          })}
        </ul>
      </section>
      {problems.length > 0 && (
        <section className="wizard-problems" aria-label={problemsHeading(validation)}>
          <h3 className="wizard-problems-title">
            <Icon name="warning" />
            {problemsHeading(validation)}
          </h3>
          <ul>
            {problems.map((p) => (
              <li key={`${p.where} ${p.reason}`} className="wizard-problem">
                <span className="wizard-problem-where">{p.where}</span>
                <span className="wizard-problem-reason">{p.reason}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
      <p className="wizard-summary">{filesSummary(validation)}</p>
      {validation.state === "INVALID" && (
        <p className="wizard-blocked">Fix the problems, then go back and try again.</p>
      )}
    </div>
  );
}
