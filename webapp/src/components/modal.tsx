import { type JSX, type ReactNode, type SyntheticEvent, useEffect, useId, useRef } from "react";
import { IconButton } from "./icon-button";

interface ModalProps {
  // The thing the dialog is about goes in a span of class "modal-subject".
  title: ReactNode;
  open: boolean;
  // small asks a question; wide shows details.
  size?: "small" | "wide";
  className?: string;
  onClose: () => void;
  // The dialog's buttons, bottom right, the main one last.
  actions?: ReactNode;
  children: ReactNode;
}

export function Modal({
  title,
  open,
  size = "small",
  className,
  onClose,
  actions,
  children,
}: ModalProps): JSX.Element {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  useEffect(() => {
    const dialog = ref.current;
    if (dialog === null) {
      return;
    }
    if (open && !dialog.open) {
      dialog.showModal();
    } else if (!open && dialog.open) {
      dialog.close();
    }
  }, [open]);
  // Escape fires "cancel": the parent decides whether the dialog closes.
  const onCancel = (e: SyntheticEvent<HTMLDialogElement>): void => {
    e.preventDefault();
    onClose();
  };
  const classes = ["modal", size === "wide" ? "modal-wide" : "", className ?? ""];
  return (
    <dialog
      ref={ref}
      className={classes.filter((c) => c !== "").join(" ")}
      aria-labelledby={titleId}
      onCancel={onCancel}
    >
      <h2 id={titleId} className="modal-title">
        {title}
      </h2>
      {children}
      {actions !== undefined && <div className="modal-actions">{actions}</div>}
      {/* Last in the dialog, so opening it still puts focus in the content; drawn in the corner. */}
      <span className="modal-close">
        <IconButton icon="close" label="Close dialog" onClick={onClose} />
      </span>
    </dialog>
  );
}
