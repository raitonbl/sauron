import type { JSX } from "react";
import { isApiError } from "../api/client";
import type { Live } from "../api/stream";
import { SESSION_ENDED } from "../lib/messages";
import { Link } from "./link";

interface ConnectionBannerProps {
  live: Live<unknown>;
}

const LOST = "Connection to Sauron lost. Showing the last known state; retrying.";

export function ConnectionBanner({ live }: ConnectionBannerProps): JSX.Element | null {
  if (live.status === "loading" || live.status === "live") {
    return null;
  }
  if (live.status === "failed" && isApiError(live.error, "NOT_FOUND")) {
    return (
      <div role="status" className="banner banner-error">
        This execution no longer exists. <Link to={{ page: "home" }}>Back to Home</Link>
      </div>
    );
  }
  if (live.status === "failed" && isApiError(live.error, "UNAUTHENTICATED")) {
    return (
      <div role="status" className="banner banner-error">
        {SESSION_ENDED}
      </div>
    );
  }
  // Any other failure is retried by watch, as a lost stream is.
  return (
    <div role="status" className="banner banner-warn">
      {LOST}
    </div>
  );
}
