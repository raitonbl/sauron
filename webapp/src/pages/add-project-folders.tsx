import type { JSX } from "react";
import type { RepositoryFolder } from "../api/types";
import { Icon } from "../components/icon";
import { folderLabel } from "../lib/project";
import type { FolderNode } from "../lib/repository";

interface AddProjectFoldersProps {
  nodes: readonly FolderNode[];
  // The paths of the folders shown open.
  open: ReadonlySet<string>;
  // The path of the project picked.
  chosen: string | undefined;
  onToggle: (path: string) => void;
  onChoose: (folder: RepositoryFolder) => void;
}

// One level of the repository's folders: a project is a radio, any other folder opens and closes.
export function AddProjectFolders(props: AddProjectFoldersProps): JSX.Element {
  const { nodes, open, chosen, onToggle, onChoose } = props;
  return (
    <ul className="add-tree">
      {nodes.map((node) => {
        const { project } = node;
        const expanded = project !== undefined || open.has(node.path);
        return (
          <li key={node.path}>
            {project !== undefined && (
              <label className="add-folder">
                <input
                  type="radio"
                  name="folder"
                  value={node.path}
                  checked={chosen === node.path}
                  onChange={() => onChoose(project)}
                />
                <Icon name="folder" size={15} />
                <span className="add-folder-name" title={node.path}>
                  {node.path === "" ? folderLabel(node.path) : node.name}
                </span>
                <span className="add-folder-chip">PROJECT</span>
              </label>
            )}
            {project === undefined && node.children.length > 0 && (
              <button
                type="button"
                className="add-folder add-folder-plain"
                aria-expanded={expanded}
                onClick={() => onToggle(node.path)}
              >
                <Icon name="chevron" size={15} />
                <Icon name="folder" size={15} />
                {node.name}
              </button>
            )}
            {project === undefined && node.children.length === 0 && (
              <span className="add-folder add-folder-plain add-folder-leaf">
                <Icon name="folder" size={15} />
                {node.name}
              </span>
            )}
            {expanded && node.children.length > 0 && (
              <AddProjectFolders {...props} nodes={node.children} />
            )}
          </li>
        );
      })}
    </ul>
  );
}
