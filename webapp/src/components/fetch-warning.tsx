import type { JSX } from "react";
import { Button } from "./button";
import { Modal } from "./modal";

interface FetchWarningProps {
  open: boolean;
  onFetch: () => void;
  onCancel: () => void;
}

// Asked before a Git project is fetched while its clone holds preset files the repository does not.
export function FetchWarning({ open, onFetch, onCancel }: FetchWarningProps): JSX.Element {
  return (
    <Modal
      title="Fetch and discard the local presets?"
      open={open}
      onClose={onCancel}
      actions={
        <>
          <Button onClick={onCancel}>Cancel</Button>
          <Button variant="destructive" onClick={onFetch}>
            Fetch and discard
          </Button>
        </>
      }
    >
      <p>
        The preset files of this project were changed in Sauron and differ from the repository. A
        fetch puts the repository's files back: those changes are lost.
      </p>
    </Modal>
  );
}
