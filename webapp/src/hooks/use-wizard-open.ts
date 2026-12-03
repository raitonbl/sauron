import { type RefObject, useEffect, useRef } from "react";
import type { ApiClient } from "../api/client";
import { openProject } from "../api/open-project";
import type { WizardAction } from "../state/wizard";

// On mount, tells the wizard the names already taken and the project fetched, so the commit it
// shows is the one the execution runs. The ref turns true once the page is gone; a later answer
// is dropped.
export function useWizardOpen(
  client: ApiClient,
  project: string,
  dispatch: (action: WizardAction) => void,
  onFetched: (fetchedAt: number) => void,
): RefObject<boolean> {
  const gone = useRef(false);
  useEffect(() => {
    gone.current = false;
    client.listExecutions({ project }).then(
      (listed) =>
        gone.current || dispatch({ type: "taken", names: listed.items.map((e) => e.name) }),
      () => undefined,
    );
    openProject(client, project).then(
      (opened) => {
        if (!gone.current) {
          onFetched(opened.fetchedAt);
          dispatch({ type: "opened", commit: opened.commit, validation: opened.validation });
        }
      },
      (error: unknown) => gone.current || dispatch({ type: "rejected", error }),
    );
    return () => {
      gone.current = true;
    };
  }, [client, project, dispatch, onFetched]);
  return gone;
}
