import { isApiError } from "../api/client";
import type { ApiErrorBody, RepositoryFolder } from "../api/types";

export interface FolderNode {
  // The folder's own name; empty for the repository's root.
  name: string;
  path: string;
  // Set when the folder holds an index file.
  project?: RepositoryFolder;
  children: FolderNode[];
}

// The folders as a tree, in the order given. The root is a node only when it is a project.
export function folderTree(folders: readonly RepositoryFolder[]): FolderNode[] {
  const roots: FolderNode[] = [];
  const known = new Map<string, FolderNode>();
  const nodeAt = (path: string): FolderNode => {
    const found = known.get(path);
    if (found !== undefined) {
      return found;
    }
    const cut = path.lastIndexOf("/");
    const node: FolderNode = { name: path.slice(cut + 1), path, children: [] };
    known.set(path, node);
    (cut === -1 ? roots : nodeAt(path.slice(0, cut)).children).push(node);
    return node;
  };
  for (const folder of folders) {
    if (folder.path === "") {
      if (folder.index) {
        roots.unshift({ name: "", path: "", project: folder, children: [] });
      }
    } else if (folder.index) {
      nodeAt(folder.path).project = folder;
    } else {
      nodeAt(folder.path);
    }
  }
  return roots;
}

// The folders on the way to a project: the ones the tree shows open at first.
export function foldersToProjects(folders: readonly RepositoryFolder[]): ReadonlySet<string> {
  const open = new Set<string>();
  for (const { path } of folders.filter((f) => f.index)) {
    for (let cut = path.lastIndexOf("/"); cut !== -1; cut = path.lastIndexOf("/", cut - 1)) {
      open.add(path.slice(0, cut));
    }
  }
  return open;
}

// Scheme and credentials left out; undefined for a path on this machine.
export function repositoryHost(uri: string): string | undefined {
  // Either scheme://host/path, or git's own host:path.
  const found =
    /^(?:[a-z][a-z0-9+.-]*:\/\/(?:[^@/]*@)?([^/:]+)|(?:[^@/]*@)?([^/:]+):(?!\/\/))/i.exec(
      uri.trim(),
    );
  return found?.[1] ?? found?.[2];
}

// The last two parts of the URI, as "owner/repository".
export function repositoryLabel(uri: string): string {
  return uri
    .trim()
    .replace(/\/+$/, "")
    .replace(/\.git$/, "")
    .split(/[/:]/)
    .filter((part) => part !== "")
    .slice(-2)
    .join("/");
}

const CAUSES: Record<Exclude<NonNullable<ApiErrorBody["cause"]>, "OTHER">, string> = {
  AUTH: "the repository refused the Git credentials of this machine. Check that this machine can read the repository, then fetch again. Nothing is entered here.",
  NOT_FOUND: "no repository is at this URI. Check the URI, then fetch again.",
  NETWORK:
    "the repository's host could not be reached, or did not answer in time. Check the connection, then fetch again.",
  REF: "the repository has no such branch, tag or commit. Check the ref, then fetch again.",
};

// What made git fail and what to do; git's own words when the cause is not one of the known ones.
// undefined for any other error.
export function gitFailureText(error: unknown): string | undefined {
  if (!isApiError(error, "GIT_FAILED")) {
    return undefined;
  }
  const { cause, message, reason } = error.body;
  return cause === undefined || cause === "OTHER" ? (message ?? reason) : CAUSES[cause];
}
