import { type FormEvent, type JSX, useState } from "react";
import { type ApiClient, isApiError } from "../api/client";
import type { RepositoryFolder, RepositoryTree } from "../api/types";
import { Breadcrumb } from "../components/breadcrumb";
import { ErrorNotice } from "../components/error-notice";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { useRoute } from "../hooks/use-route";
import { plural } from "../lib/format";
import { folderLabel, projectFolders, tagsOf } from "../lib/project";
import { NewExecutionField } from "./new-execution-field";

interface AddProjectPageProps {
  client: ApiClient;
}

type Fetched =
  | { status: "idle" }
  | { status: "busy" }
  | { status: "failed"; error: unknown }
  | { status: "ready"; tree: RepositoryTree; ref: string };

const MAIN = "main";

// The refusals of the API that name a field, so each shows beside its input.
function fieldErrors(error: unknown): Record<string, string[]> {
  const out: Record<string, string[]> = {};
  if (isApiError(error)) {
    for (const d of error.body.detail ?? []) {
      out[d.field] = [...(out[d.field] ?? []), d.reason];
    }
  }
  return out;
}

export function AddProjectPage({ client }: AddProjectPageProps): JSX.Element {
  const { navigate } = useRoute();
  const [uri, setUri] = useState("");
  const [ref, setRef] = useState("");
  const [fetched, setFetched] = useState<Fetched>({ status: "idle" });
  const [folder, setFolder] = useState<RepositoryFolder>();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [tags, setTags] = useState("");
  const [adding, setAdding] = useState(false);
  const [addError, setAddError] = useState<unknown>();

  const fetchRepository = (e: FormEvent): void => {
    e.preventDefault();
    const at = ref.trim() === "" ? MAIN : ref.trim();
    setFetched({ status: "busy" });
    setFolder(undefined);
    client.browseRepository(uri.trim(), at).then(
      (tree) => setFetched({ status: "ready", tree, ref: at }),
      (error: unknown) => setFetched({ status: "failed", error }),
    );
  };

  // What the index of the folder says fills the details; the name cannot change after the add.
  const choose = (f: RepositoryFolder): void => {
    setFolder(f);
    setName(f.name ?? "");
    setDescription(f.description ?? "");
    setTags((f.tags ?? []).join(", "));
    setAddError(undefined);
  };

  const add = (e: FormEvent): void => {
    e.preventDefault();
    if (fetched.status !== "ready" || folder === undefined) {
      return;
    }
    setAdding(true);
    setAddError(undefined);
    client
      .addProject({
        uri: uri.trim(),
        ref: fetched.ref,
        ...(folder.path === "" ? {} : { subPath: folder.path }),
        name: name.trim(),
        ...(description.trim() === "" ? {} : { description: description.trim() }),
        ...(tagsOf(tags).length === 0 ? {} : { tags: tagsOf(tags) }),
      })
      .then(
        (project) => navigate({ page: "project", name: project.name, tab: "executions" }),
        (error: unknown) => {
          setAdding(false);
          setAddError(error);
        },
      );
  };

  const folders = fetched.status === "ready" ? projectFolders(fetched.tree) : [];
  const errors = fieldErrors(addError);
  // A refusal with no field to show it beside is told as a notice.
  const unplaced = addError !== undefined && Object.keys(errors).length === 0;
  return (
    <div className="wizard-page">
      <Breadcrumb items={[{ label: "Home", to: { page: "home" } }, { label: "Add project" }]} />
      <section className="wizard-head">
        <h1 className="page-title">Add a Git project</h1>
        <p className="page-lead">
          Point Sauron at a repository and pick the project inside it. Local projects need no
          adding: every folder in Sauron's home with an index file is listed on its own.
        </p>
      </section>
      <div className="wizard-body">
        <form
          className="wizard-section"
          aria-labelledby="add-repository"
          onSubmit={fetchRepository}
        >
          <h2 id="add-repository" className="wizard-section-title">
            Repository
          </h2>
          <NewExecutionField
            label="URI"
            required
            hint="Any address git accepts. Credentials come from this machine's git, never from here."
            errors={fetched.status === "failed" ? fieldErrors(fetched.error).uri : undefined}
            input={(props) => (
              <input
                {...props}
                type="text"
                className="input input-mono"
                required
                autoComplete="off"
                value={uri}
                onChange={(e) => {
                  setUri(e.target.value);
                  setFetched({ status: "idle" });
                  setFolder(undefined);
                }}
              />
            )}
          />
          <NewExecutionField
            label="Ref"
            hint="A branch, a tag or a commit. Left empty, it is main."
            input={(props) => (
              <input
                {...props}
                type="text"
                className="input input-mono"
                autoComplete="off"
                value={ref}
                onChange={(e) => {
                  setRef(e.target.value);
                  setFetched({ status: "idle" });
                  setFolder(undefined);
                }}
              />
            )}
          />
          <div>
            <button
              type="submit"
              className="button"
              disabled={uri.trim() === "" || fetched.status === "busy"}
            >
              {fetched.status === "ready" ? "Fetch again" : "Fetch"}
            </button>
          </div>
          <div role="status">
            {fetched.status === "busy" && <p className="muted">Fetching the repository…</p>}
            {fetched.status === "failed" && <ErrorNotice error={fetched.error} alert={false} />}
            {fetched.status === "ready" && (
              <p className="wizard-status">
                <span className="wizard-status-badge">OK</span>
                <span className="wizard-status-text">
                  Fetched <code>{fetched.ref}</code> at{" "}
                  <code title={fetched.tree.commit}>{fetched.tree.commit.slice(0, 7)}</code> with
                  the Git credentials of this machine.
                </span>
              </p>
            )}
          </div>
        </form>
        {fetched.status === "ready" && (
          <form className="wizard-section" aria-labelledby="add-folder" onSubmit={add}>
            <h2 id="add-folder" className="wizard-section-title">
              Project folder
            </h2>
            <p className="field-hint">
              A folder with an index file is a project. Pick the one to add.
            </p>
            {folders.length === 0 ? (
              <p className="muted">No folder of this repository holds an index file.</p>
            ) : (
              <fieldset className="wizard-folders">
                <legend className="visually-hidden">Project folders</legend>
                {folders.map((f) => (
                  <label key={f.path} className="wizard-folder">
                    <input
                      type="radio"
                      name="folder"
                      value={f.path}
                      checked={folder?.path === f.path}
                      onChange={() => choose(f)}
                    />
                    <span className="wizard-folder-icon">
                      <Icon name="folder" size={20} />
                    </span>
                    <span className="wizard-mono wizard-folder-name" title={f.path}>
                      {folderLabel(f.path)}
                    </span>
                    <span className="wizard-folder-count">
                      {plural(f.numberOfFeatures, "file", "files")}
                    </span>
                  </label>
                ))}
              </fieldset>
            )}
            <p className="wizard-files-total">
              {plural(folders.length, "project", "projects")} in this repository
            </p>
            {folder !== undefined && (
              <>
                <h2 className="wizard-section-title">{folder.name ?? folderLabel(folder.path)}</h2>
                <p className="field-hint">
                  Filled in from the index. Change them before adding: the name cannot change later.
                </p>
                <NewExecutionField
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
                      value={name}
                      onChange={(e) => setName(e.target.value)}
                    />
                  )}
                />
                <NewExecutionField
                  label="Description"
                  optional
                  errors={errors.description}
                  input={(props) => (
                    <input
                      {...props}
                      type="text"
                      className="input"
                      autoComplete="off"
                      value={description}
                      onChange={(e) => setDescription(e.target.value)}
                    />
                  )}
                />
                <NewExecutionField
                  label="Tags"
                  optional
                  hint="Separated by commas."
                  errors={errors.tags}
                  input={(props) => (
                    <input
                      {...props}
                      type="text"
                      className="input input-mono"
                      autoComplete="off"
                      value={tags}
                      onChange={(e) => setTags(e.target.value)}
                    />
                  )}
                />
                {unplaced && <ErrorNotice error={addError} />}
                <div className="wizard-actions-end">
                  <Link to={{ page: "home" }} className="button">
                    Cancel
                  </Link>
                  <button
                    type="submit"
                    className="button button-primary"
                    disabled={adding || name.trim() === ""}
                  >
                    Add project
                  </button>
                </div>
              </>
            )}
          </form>
        )}
      </div>
    </div>
  );
}
