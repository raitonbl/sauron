import type { JSX, ReactNode } from "react";
import { Modal } from "./modal";

interface SidePanelProps {
  title: ReactNode;
  open: boolean;
  onClose: () => void;
  // The form's buttons, bottom right, the main one last.
  actions?: ReactNode;
  children: ReactNode;
}

// A form that edits one item of a list: on the right, the list still visible behind it.
export function SidePanel(props: SidePanelProps): JSX.Element {
  return <Modal {...props} className="side-panel" />;
}
