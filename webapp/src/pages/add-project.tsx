import { type FormEvent, type JSX, useRef, useState } from "react";
import type { ApiClient } from "../api/client";
import type { RepositoryFolder, RepositoryTree } from "../api/types";
import { Banner } from "../components/banner";
import { Breadcrumb } from "../components/breadcrumb";
import { Button } from "../components/button";
import { EmptyState } from "../components/empty-state";
import { ErrorNotice } from "../components/error-notice";
import { Field } from "../components/field";
import { Icon } from "../components/icon";
import { Link } from "../components/link";
import { useRoute } from "../hooks/use-route";
import { plural } from "../lib/format";
import { fieldErrorsOf, projectFolders, tagsOf } from "../lib/project";
import {
  foldersToProjects,
  folderTree,
  gitFailureText,
  repositoryHost,
  repositoryLabel,
} from "../lib/repository";
import { AddProjectDetails, type ProjectDetails } from "./add-project-details";
import { AddProjectFolders } from "./add-project-folders";

interface AddProjectPageProps {
  client: ApiClient;
}

type Fetched =
  | { status: "idle" }
  | { status: "busy"; ref: string }
  | { status: "failed"; error: unknown; ref: string }
  | { status: "ready"; tree: RepositoryTree; ref: string };

const MAIN = "main";

export function AddProjectPage({ client }: AddProjectPageProps): JSX.Element {
  const { navigate } = useRoute();
  const [uri, setUri] = useState("");
  const [ref, setRef] = useState("");
  const [fetched, setFetched] = useState<Fetched>({ status: "idle" });
  const [folder, setFolder] = useState<RepositoryFolder>();
  // The folders shown open, by path.
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());
  const [details, setDetails] = useState<ProjectDetails>({ name: "", description: "", tags: "" });
  const [adding, setAdding] = useState(false);
  const [addError, setAddError] = useState<unknown>();
  // Bumped on each Fetch and each edit of the URI or the Ref, so an answer for older input is dropped.
  const request = useRef(0);

  const edited = (): void => {
    request.current++;
    setFetched({ status: "idle" });
    setFolder(undefined);
  };

  const fetchRepository = (e: FormEvent): void => {
    e.preventDefault();
    const at = ref.trim() === "" ? MAIN : ref.trim();
    const mine = ++request.current;
    setFetched({ status: "busy", ref: at });
    setFolder(undefined);
    client.browseRepository(uri.trim(), at).then(
      (tree) => {
        if (mine === request.current) {
          setOpen(foldersToProjects(tree.folder));
          setFetched({ status: "ready", tree, ref: at });
        }
      },
      (error: unknown) =>
        mine === request.current && setFetched({ status: "failed", error, ref: at }),
    );
  };

  const toggle = (path: string): void =>
    setOpen((was) => {
      const next = new Set(was);
      if (!next.delete(path)) {
        next.add(path);
      }
      return next;
    });

  // What the index of the folder says fills the details; the name cannot change after the add.
  const choose = (f: RepositoryFolder): void => {
    setFolder(f);
    setDetails({
      name: f.name ?? "",
      description: f.description ?? "",
      tags: (f.tags ?? []).join(", "),
    });
    setAddError(undefined);
  };

  // Why Add project is not available yet; undefined once it is.
  const locked =
    fetched.status !== "ready"
      ? "Fetch the repository to pick a project"
      : folder === undefined
        ? "Pick a project folder"
        : details.name.trim() === ""
          ? "Give the project a name"
          : undefined;

  const add = (e: FormEvent): void => {
    e.preventDefault();
    if (fetched.status !== "ready" || folder === undefined || locked !== undefined) {
      return;
    }
    setAdding(true);
    setAddError(undefined);
    const description = details.description.trim();
    const tags = tagsOf(details.tags);
    client
      .addProject({
        uri: uri.trim(),
        ref: fetched.ref,
        ...(folder.path === "" ? {} : { subPath: folder.path }),
        name: details.name.trim(),
        ...(description === "" ? {} : { description }),
        ...(tags.length === 0 ? {} : { tags }),
      })
      .then(
        (project) => navigate({ page: "project", name: project.name, tab: "executions" }),
        (error: unknown) => {
          setAdding(false);
          setAddError(error);
        },
      );
  };

  const projects = fetched.status === "ready" ? projectFolders(fetched.tree).length : 0;
  const errors = fieldErrorsOf(addError);
  // A refusal with no field to show it beside is told as a notice.
  const unplaced = addError !== undefined && Object.keys(errors).length === 0;
  const host = repositoryHost(uri);
  const gitFailure = fetched.status === "failed" ? gitFailureText(fetched.error) : undefined;
  return (
    <div className="add-page">
      <Breadcrumb items={[{ label: "Home", to: { page: "home" } }, { label: "Add project" }]} />
      <section className="add-section">
        <h1 className="page-title">Add a Git project</h1>
        <p className="page-lead">
          Point Sauron at a repository and pick the project inside it. Local projects need no
          adding: every folder in Sauron's home with an index file is listed on its own.
        </p>
      </section>
      <form className="add-section" aria-labelledby="add-repository" onSubmit={fetchRepository}>
        <h2 id="add-repository">Repository</h2>
        <div className="add-repository">
          <Field
            label="URI"
            required
            errors={fetched.status === "failed" ? fieldErrorsOf(fetched.error).uri : undefined}
            input={(props) => (
              <input
                {...props}
                // Not "url": git also takes addresses such as git@host:path.
                type="text"
                className="input input-mono"
                required
                autoComplete="off"
                value={uri}
                onChange={(e) => {
                  setUri(e.target.value);
                  edited();
                }}
              />
            )}
          />
          <Field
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
                  edited();
                }}
              />
            )}
          />
          <div className="add-fetch">
            <Button
              type="submit"
              icon="retry"
              disabled={uri.trim() === "" || fetched.status === "busy"}
            >
              {fetched.status === "busy"
                ? "Fetching"
                : fetched.status === "idle"
                  ? "Fetch"
                  : "Fetch again"}
            </Button>
          </div>
        </div>
        {fetched.status === "busy" && (
          <div role="status" className="banner add-fetching">
            <span className="badge badge-running">
              <Icon name="play" size={12} />
              FETCHING
            </span>
            <span className="banner-text">
              Fetching <code>{fetched.ref}</code>
              {host !== undefined && ` from ${host}`}. This can take a minute for a large
              repository.
            </span>
          </div>
        )}
        {fetched.status === "failed" &&
          (gitFailure === undefined ? (
            <ErrorNotice error={fetched.error} />
          ) : (
            <Banner kind="failed">
              Could not fetch <code>{fetched.ref}</code>: {gitFailure}
            </Banner>
          ))}
        {fetched.status === "ready" && (
          <Banner kind="ok">
            Fetched <code>{fetched.ref}</code> at{" "}
            <code title={fetched.tree.commit}>{fetched.tree.commit.slice(0, 7)}</code> with the Git
            credentials of this machine.
          </Banner>
        )}
      </form>
      <form className="add-section" onSubmit={add}>
        {fetched.status === "ready" && (
          <section className="add-section" aria-labelledby="add-folder">
            <div>
              <h2 id="add-folder">Project folder</h2>
              <p className="field-hint">
                A folder with an index file is a project. Pick the one to add.
              </p>
            </div>
            {projects === 0 ? (
              <EmptyState icon="folder" title="No project in this repository">
                No folder of this repository holds an index file.
              </EmptyState>
            ) : (
              <div className="add-picker">
                <div className="add-folders">
                  <p className="add-repository-name">
                    <Icon name="branch" size={15} />
                    {repositoryLabel(uri)}
                  </p>
                  <fieldset className="add-fieldset">
                    <legend className="visually-hidden">Project folders</legend>
                    <AddProjectFolders
                      nodes={folderTree(fetched.tree.folder)}
                      open={open}
                      chosen={folder?.path}
                      onToggle={toggle}
                      onChoose={choose}
                    />
                  </fieldset>
                  <p className="muted add-total">
                    {plural(projects, "project", "projects")} in this repository
                  </p>
                </div>
                {folder !== undefined && (
                  <AddProjectDetails
                    folder={folder}
                    details={details}
                    onChange={setDetails}
                    errors={errors}
                  />
                )}
              </div>
            )}
          </section>
        )}
        {unplaced && <ErrorNotice error={addError} />}
        <div className="add-actions">
          <Link to={{ page: "home" }} className="button">
            Cancel
          </Link>
          <Button type="submit" variant="primary" icon="plus" locked={locked} disabled={adding}>
            Add project
          </Button>
        </div>
      </form>
    </div>
  );
}
