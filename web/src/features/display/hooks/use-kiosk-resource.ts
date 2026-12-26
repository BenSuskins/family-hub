"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { displayRequest } from "@/features/display/api/display-api";

type KioskResource<T> = {
  data: T | null;
  error: string;
  setError: (message: string) => void;
  reload: () => Promise<void>;
};

type ResourceResult<T> = { data: T; error: "" } | { data: null; error: string };

type ResourceState<T> = { key: string; data: T | null; error: string };

async function requestResource<T>(
  path: string,
  token: string,
): Promise<ResourceResult<T>> {
  try {
    return { data: await displayRequest<T>(path, token), error: "" };
  } catch {
    return {
      data: null,
      error: "This family information is unavailable right now.",
    };
  }
}

/**
 * Loads one resource. A failed refresh keeps the data already loaded for the
 * same path and token, but another path or token never shows that data.
 */
export function useKioskResource<T>(
  path: string,
  token: string,
): KioskResource<T> {
  const key = JSON.stringify([path, token]);
  const [state, setState] = useState<ResourceState<T>>({
    key,
    data: null,
    error: "",
  });
  const requestGeneration = useRef(0);

  const load = useCallback(async () => {
    const generation = ++requestGeneration.current;
    const result = await requestResource<T>(path, token);
    if (generation !== requestGeneration.current) return;
    setState((previous) => {
      const saved = previous.key === key ? previous.data : null;
      return { key, data: result.data ?? saved, error: result.error };
    });
  }, [key, path, token]);

  const setError = useCallback(
    (error: string) =>
      setState((previous) =>
        previous.key === key ? { ...previous, error } : previous,
      ),
    [key],
  );

  useEffect(() => {
    void load();
    return () => {
      requestGeneration.current += 1;
    };
  }, [load]);

  const isCurrent = state.key === key;
  return {
    data: isCurrent ? state.data : null,
    error: isCurrent ? state.error : "",
    setError,
    reload: load,
  };
}
