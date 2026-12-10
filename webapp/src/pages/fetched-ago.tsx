import type { JSX } from "react";
import { useNow } from "../hooks/use-now";
import { ago } from "../lib/format";

interface FetchedAgoProps {
  // When the fetch answered, in milliseconds.
  at: number;
}

// On its own, so the passing time draws this text again and nothing around it.
export function FetchedAgo({ at }: FetchedAgoProps): JSX.Element {
  const now = useNow(true);
  const iso = new Date(at).toISOString();
  return <time dateTime={iso}>{ago(iso, now)}</time>;
}
