import type { JSX } from "react";
import { Modal } from "./modal";

interface FetchWarningProps {
  open: boolean;
  onFetch: () => void;
  onCancel: () => void;
}

// Asked before a Git project is fetched while its clone holds preset files the repository does not.
export function FetchWarning({ open, onFetch, onCancel }: FetchWarningProps): JSX.Element {
  return (
    <Modal title="Fetch and discard the local presets?" open={open} onClose={onCancel}>
      <p>
        The preset files of this project were changed in Sauron and differ from the repository. A
        fetch puts the repository's files back: those changes are lost.
      </p>
      <div className="leave-actions">
        <button type="button" className="button" onClick={onCancel}>
          Cancel
        </button>
        <button type="button" className="button button-danger" onClick={onFetch}>
          Fetch and discard
        </button>
      </div>
    </Modal>
  );
}
