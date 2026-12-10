import { type JSX, useEffect, useId, useRef } from "react";
import { type ApiClient, isApiError } from "../api/client";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { useResource } from "../hooks/use-resource";
import { gherkinLine } from "../lib/gherkin";

interface ProjectFileViewerProps {
  client: ApiClient;
  project: string;
  // The commit a Git project was fetched at: the file is read there.
  commit?: string | undefined;
  path: string;
  // A new revision reads the file again.
  revision: number;
  // The lines that hold a problem.
  problems: readonly number[];
  // A new object asks for its line to be scrolled to and focused once the file is shown.
  target?: { path: string; line: number };
}

function failure(error: unknown): JSX.Element {
  if (isApiError(error, "FILE_TOO_LARGE")) {
    return <p className="muted">This file is larger than 1 MiB, too large to show.</p>;
  }
  if (isApiError(error, "COMMIT_CHANGED")) {
    return <p className="muted">The project changed after it was fetched. Fetch again.</p>;
  }
  if (isApiError(error, "NOT_FOUND")) {
    return <p className="muted">This file is no longer in the project. Check again.</p>;
  }
  return <ErrorNotice error={error} alert={false} />;
}

export function ProjectFileViewer({
  client,
  project,
  commit,
  path,
  revision,
  problems,
  target,
}: ProjectFileViewerProps): JSX.Element {
  const id = useId();
  const file = useResource(`${project}\n${commit ?? ""}\n${path}\n${revision}`, () =>
    client.readProjectFile(project, path, commit),
  );
  // A trailing newline ends the last line; it starts no new one.
  const gherkin = path.endsWith(".feature");
  const lines = file.status === "ready" ? file.value.replace(/\n$/, "").split("\n") : [];
  const text = useRef<HTMLElement>(null);
  // Each target is met once, so reading the file again does not pull focus back to it.
  const met = useRef<object>(undefined);
  useEffect(() => {
    if (
      file.status !== "ready" ||
      target === undefined ||
      target.path !== path ||
      met.current === target
    ) {
      return;
    }
    met.current = target;
    text.current?.querySelector<HTMLElement>(`#line-${target.line}`)?.focus();
  }, [file.status, target, path]);
  return (
    <section className="file-viewer" aria-labelledby={`${id}-path`}>
      <header className="file-viewer-head">
        <span id={`${id}-path`} className="wizard-mono file-viewer-path" title={path}>
          <Icon name="file" size={15} />
          {path}
        </span>
        <span className="read-only-badge">Read only</span>
      </header>
      <div role="status" className="file-viewer-status">
        {file.status === "loading" && <p className="muted">Loading the file…</p>}
        {file.status === "failed" && failure(file.error)}
      </div>
      {file.status === "ready" && (
        <section
          ref={text}
          className="file-viewer-text"
          aria-label={`Content of ${path}`}
          // biome-ignore lint/a11y/noNoninteractiveTabindex: a scrolling region must be reachable by keyboard.
          tabIndex={0}
        >
          <FileLines lines={lines} first={1} gherkin={gherkin} problems={problems} />
        </section>
      )}
    </section>
  );
}

interface FileLinesProps {
  lines: readonly string[];
  // The number of the first line given.
  first: number;
  gherkin: boolean;
  problems: readonly number[];
}

// Numbered lines; a line with a problem is marked and can take focus, by its id line-N.
export function FileLines({ lines, first, gherkin, problems }: FileLinesProps): JSX.Element {
  return (
    <>
      {lines.map((line, index) => {
        const number = first + index;
        const problem = problems.includes(number);
        return (
          <div
            key={number}
            id={problem ? `line-${number}` : undefined}
            className={problem ? "file-line file-line-problem" : "file-line"}
            tabIndex={problem ? -1 : undefined}
          >
            <span className="file-line-number" aria-hidden="true">
              {number}
            </span>
            <code className="file-line-text">
              {(gherkin ? gherkinLine(line) : [{ kind: "text", text: line }]).map((token, i) =>
                token.kind === "text" ? (
                  token.text
                ) : (
                  // biome-ignore lint/suspicious/noArrayIndexKey: tokens never move within a line.
                  <span key={i} className={`gherkin-${token.kind}`}>
                    {token.text}
                  </span>
                ),
              )}
            </code>
            {problem && <span className="visually-hidden"> (has a problem)</span>}
          </div>
        );
      })}
    </>
  );
}
