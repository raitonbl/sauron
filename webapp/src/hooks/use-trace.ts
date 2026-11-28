import { useEffect, useRef, useState } from "react";
import type { ApiClient } from "../api/client";
import type { Trace } from "../api/types";

const POLL_MS = 5000;

// Reads once, then every 5 s while following; when following turns false, one last read.
export function useTrace(
  client: ApiClient,
  executionId: string,
  scenarioId: string,
  following: boolean,
): Trace | undefined {
  const [trace, setTrace] = useState<Trace | undefined>(undefined);
  const latest = useRef(client);
  latest.current = client;

  useEffect(() => {
    let active = true;
    const read = (): void => {
      latest.current.getTrace(executionId, scenarioId).then(
        (value) => active && setTrace(value),
        // A failed read is retried by the next poll; the trace held stays.
        () => {},
      );
    };
    read();
    const timer = following ? setInterval(read, POLL_MS) : undefined;
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [executionId, scenarioId, following]);

  return trace;
}
