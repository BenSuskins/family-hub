"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type MutableRefObject,
} from "react";
import {
  displayTokenKey,
  snapshotKey,
  localMocksEnabled,
  writeStorage,
  removeStorage,
  displayRequest,
  DisplayAccessRevoked,
} from "@/features/display/api/display-api";
import { requestSections } from "@/features/display/api/snapshot-requests";
import { resourceName } from "@/features/display/model/display-formatters";
import type {
  DisplaySettings,
  Snapshot,
} from "@/features/display/model/display-types";
import {
  buildSnapshot,
  readStoredSnapshot,
} from "@/features/display/api/snapshot";
import { dayKeyAt } from "@/lib/display-logic";

type HomeInfo = { timezone: string; familyName?: string };

type DisplaySnapshotState = {
  snapshot: Snapshot | null;
  householdName: string;
  loading: boolean;
  failures: string[];
  refresh: () => Promise<void>;
};

export function useDisplaySnapshot(
  token: string,
  clockRef: MutableRefObject<Date | null>,
  onAccessRevoked: () => void,
  onRefreshComplete?: () => void,
): DisplaySnapshotState {
  const { snapshot, householdName, snapshotRef, show, forget } =
    useShownSnapshot();
  const [loading, setLoading] = useState(true);
  const [failures, setFailures] = useState<string[]>([]);
  const refreshInFlight = useRef(false);

  const refresh = useCallback(async () => {
    if (!token || refreshInFlight.current) return;
    refreshInFlight.current = true;
    try {
      const now = () =>
        (localMocksEnabled ? clockRef.current : null) ?? new Date();
      setFailures(await loadSnapshot(token, snapshotRef.current, now, show));
    } catch (reason) {
      if (reason instanceof DisplayAccessRevoked) {
        forget();
        onAccessRevoked();
        setFailures([]);
      } else {
        setFailures([
          "Display settings could not be reached. The display will retry.",
        ]);
      }
    } finally {
      setLoading(false);
      refreshInFlight.current = false;
      onRefreshComplete?.();
    }
  }, [
    token,
    clockRef,
    snapshotRef,
    show,
    forget,
    onAccessRevoked,
    onRefreshComplete,
  ]);

  useMockClockChanges(token, refresh);
  useEffect(() => {
    if (!token) return;
    void refresh();
    const timer = window.setInterval(() => void refresh(), 60_000);
    const reconnect = () => void refresh();
    window.addEventListener("online", reconnect);
    return () => {
      window.clearInterval(timer);
      window.removeEventListener("online", reconnect);
    };
  }, [token, refresh]);

  return { snapshot, householdName, loading, failures, refresh };
}

function useShownSnapshot() {
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
  const [householdName, setHouseholdName] = useState("Family");
  const snapshotRef = useRef<Snapshot | null>(null);

  const show = useCallback((next: Snapshot) => {
    snapshotRef.current = next;
    setSnapshot(next);
    if (next.householdName) setHouseholdName(next.householdName);
  }, []);
  const forget = useCallback(() => {
    removeStorage(displayTokenKey);
    if (snapshotRef.current?.displayId)
      removeStorage(snapshotKey(snapshotRef.current.displayId));
    snapshotRef.current = null;
    setSnapshot(null);
  }, []);

  return { snapshot, householdName, snapshotRef, show, forget };
}

function useMockClockChanges(token: string, refresh: () => Promise<void>) {
  useEffect(() => {
    if (!localMocksEnabled || !token) return;
    const refreshForMockClock = () => void refresh();
    window.addEventListener(
      "family-hub:mock-clock-changed",
      refreshForMockClock,
    );
    return () =>
      window.removeEventListener(
        "family-hub:mock-clock-changed",
        refreshForMockClock,
      );
  }, [token, refresh]);
}

/**
 * Shows the saved snapshot straight away, then the updated one.
 * Returns what went wrong, in words for the display.
 */
async function loadSnapshot(
  token: string,
  current: Snapshot | null,
  readClock: () => Date,
  show: (snapshot: Snapshot) => void,
): Promise<string[]> {
  const [settingsResult, homeResult] = await Promise.allSettled([
    displayRequest<DisplaySettings>("/api/display/settings", token),
    displayRequest<HomeInfo>("/api/display/home-info", token),
  ]);
  if (settingsResult.status === "rejected") throw settingsResult.reason;
  const { id: displayId, enabledSections = [] } = settingsResult.value;
  if (!displayId)
    throw new Error("The server returned incomplete display settings.");

  const previous =
    current?.displayId === displayId ? current : readStoredSnapshot(displayId);
  if (previous) show(previous);
  if (
    homeResult.status === "rejected" &&
    homeResult.reason instanceof DisplayAccessRevoked
  )
    throw homeResult.reason;

  const home = resolveHome(homeResult, previous);
  const now = readClock();
  const today = dayKeyAt(now, home.timezone);
  const responses = await requestSections(
    new Set(enabledSections),
    today,
    token,
  );
  const next = buildSnapshot(responses, {
    ...home,
    displayId,
    enabledSections,
    now,
    today,
    homeUpdated: homeResult.status === "fulfilled",
    previous,
  });
  show(next);

  const failures = responses.outcomes
    .filter(({ succeeded }) => !succeeded)
    .map(({ resource }) => resourceName(resource));
  if (homeResult.status === "rejected") failures.unshift("Home settings");
  const homeUpdated = homeResult.status === "fulfilled" ? 1 : 0;
  const isWorthSaving =
    previous !== null || responses.successes.length + homeUpdated > 1;
  const saved =
    !isWorthSaving ||
    writeStorage(snapshotKey(displayId), JSON.stringify(next));
  if (!saved && !failures.length)
    return [
      "This browser cannot save display data. It will refresh again when reopened.",
    ];
  return [...new Set(failures)];
}

function resolveHome(
  result: PromiseSettledResult<HomeInfo>,
  previous: Snapshot | null,
) {
  if (result.status === "fulfilled")
    return {
      timezone: result.value.timezone,
      householdName: result.value.familyName?.trim() || "Family",
    };
  return {
    timezone: previous?.timezone ?? "Europe/London",
    householdName: previous?.householdName || "Family",
  };
}
