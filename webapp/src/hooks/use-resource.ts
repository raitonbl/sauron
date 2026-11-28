import { useEffect, useRef, useState } from "react";

export type Resource<T> =
  | { status: "loading" }
  | { status: "ready"; value: T }
  | { status: "failed"; error: unknown };

// Loads once per key; an answer for a key no longer current is dropped.
export function useResource<T>(key: string, load: () => Promise<T>): Resource<T> {
  const [resource, setResource] = useState<Resource<T>>({ status: "loading" });
  const latest = useRef(load);
  latest.current = load;
  // biome-ignore lint/correctness/useExhaustiveDependencies: the key alone decides when to reload.
  useEffect(() => {
    let current = true;
    setResource({ status: "loading" });
    latest.current().then(
      (value) => current && setResource({ status: "ready", value }),
      (error: unknown) => current && setResource({ status: "failed", error }),
    );
    return () => {
      current = false;
    };
  }, [key]);
  return resource;
}
