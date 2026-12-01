import type { JSX } from "react";
import { isApiError } from "../api/client";

interface ErrorNoticeProps {
  error: unknown;
  // False inside a polite live region, which announces the notice instead.
  alert?: boolean;
}

export function ErrorNotice({ error, alert = true }: ErrorNoticeProps): JSX.Element {
  const role = alert ? "alert" : undefined;
  if (!isApiError(error)) {
    return (
      <div role={role} className="notice notice-error">
        <p>Something went wrong. Try again.</p>
      </div>
    );
  }
  const { reason, message, detail = [] } = error.body;
  return (
    <div role={role} className="notice notice-error">
      <p className="notice-title">{reason}</p>
      {message !== undefined && <p>{message}</p>}
      {detail.length > 0 && (
        <ul>
          {detail.map((d) => (
            <li key={`${d.field ?? ""}:${d.code}:${d.reason}`}>
              {d.field !== undefined && <code>{d.field}</code>} {d.reason}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
