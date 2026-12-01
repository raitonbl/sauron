import { type JSX, type ReactNode, type SyntheticEvent, useEffect, useId, useRef } from "react";

interface ModalProps {
  title: ReactNode;
  open: boolean;
  className?: string;
  onClose: () => void;
  children: ReactNode;
}

export function Modal({ title, open, className, onClose, children }: ModalProps): JSX.Element {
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
  return (
    <dialog
      ref={ref}
      className={className === undefined ? "modal" : `modal ${className}`}
      aria-labelledby={titleId}
      onCancel={onCancel}
    >
      <h2 id={titleId} className="modal-title">
        {title}
      </h2>
      {children}
    </dialog>
  );
}
