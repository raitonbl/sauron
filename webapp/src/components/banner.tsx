import type { JSX, ReactNode } from "react";
import { Icon, type IconName } from "./icon";
import { IconButton } from "./icon-button";

// ok and invalid are the verdict of a check; failed is an action that failed; success one that landed.
type BannerKind = "ok" | "invalid" | "failed" | "success";

interface BannerProps {
  kind: BannerKind;
  // One sentence: the count for a check, what failed and what to do for a failure.
  children: ReactNode;
  // Draws a close button; without it the banner stays.
  onDismiss?: () => void;
}

const PILLS: Record<Exclude<BannerKind, "success">, { word: string; icon: IconName }> = {
  ok: { word: "OK", icon: "check" },
  invalid: { word: "INVALID", icon: "close" },
  failed: { word: "FAILED", icon: "close" },
};

export function Banner({ kind, children, onDismiss }: BannerProps): JSX.Element {
  return (
    <div role={kind === "failed" ? "alert" : "status"} className={`banner banner-${kind}`}>
      {kind === "success" ? (
        <span className="banner-icon">
          <Icon name="check" size={14} />
        </span>
      ) : (
        <span className={`badge badge-${kind}`}>
          <Icon name={PILLS[kind].icon} size={12} />
          {PILLS[kind].word}
        </span>
      )}
      <span className="banner-text">{children}</span>
      {onDismiss !== undefined && <IconButton icon="close" label="Dismiss" onClick={onDismiss} />}
    </div>
  );
}
