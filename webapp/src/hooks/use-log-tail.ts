import { useEffect, useRef, useState } from "react";
import type { ApiClient } from "../api/client";
import { appendLog, EMPTY_TAIL, type LogTail } from "../state/log";

const POLL_MS = 2000;
const PAGE = 1000;

// Reads every page held by the server at once, then every 2 s while following; when following
// turns false, one last read.
export function useLogTail(
  client: ApiClient,
  executionId: string,
  scenarioId: string,
  following: boolean,
): LogTail {
  const [tail, setTail] = useState<LogTail>(EMPTY_TAIL);
  const held = useRef(tail);
  held.current = tail;
  const latest = useRef(client);
  latest.current = client;

  useEffect(() => {
    let active = true;
    // A poll is skipped while pages are still being read, so no offset is asked twice.
    let reading = false;
    const read = (offset: number): void => {
      reading = true;
      latest.current.listLog(executionId, scenarioId, offset, PAGE).then(
        (page) => {
          if (!active) {
            return;
          }
          setTail((t) => appendLog(t, page, offset));
          const next = offset + page.items.length;
          if (page.items.length > 0 && next < page.totalCount) {
            read(next);
            return;
          }
          reading = false;
        },
        // A failed read is retried by the next poll; the lines held stay.
        () => {
          reading = false;
        },
      );
    };
    const poll = (): void => {
      if (!reading) {
        read(held.current.lines.length);
      }
    };
    poll();
    const timer = following ? setInterval(poll, POLL_MS) : undefined;
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [executionId, scenarioId, following]);

  return tail;
}
