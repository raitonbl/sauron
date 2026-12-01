import { useEffect, useRef, useState } from "react";
import { type Live, type WatchOptions, watch } from "../api/stream";

// Watches for as long as the key stays the same; a new key starts over from "loading".
export function useLive<S>(key: string, options: Omit<WatchOptions<S>, "onChange">): Live<S> {
  const [live, setLive] = useState<Live<S>>({ status: "loading" });
  const latest = useRef(options);
  latest.current = options;
  // biome-ignore lint/correctness/useExhaustiveDependencies: the key alone decides when to re-watch.
  useEffect(() => watch({ ...latest.current, onChange: setLive }), [key]);
  return live;
}
