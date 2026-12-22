import {
  calendarKey,
  calendarWeekKeys,
  type SnapshotResponses,
} from "@/features/display/api/snapshot-requests";
import {
  readStorage,
  removeStorage,
  snapshotKey,
} from "@/features/display/api/display-api";
import { eventDateKey } from "@/features/display/model/dashboard-view";
import type {
  DisplayEvent,
  Snapshot,
} from "@/features/display/model/display-types";
import { addDaysKey, isDisplaySnapshot } from "@/lib/display-logic";

type CalendarResponse = {
  events?: DisplayEvent[];
  availability?: Record<string, string>;
};

type SnapshotContext = {
  displayId: string;
  householdName: string;
  timezone: string;
  enabledSections: string[];
  now: Date;
  today: string;
  homeUpdated: boolean;
  previous: Snapshot | null;
};

export function readStoredSnapshot(displayId: string): Snapshot | null {
  const storageKey = snapshotKey(displayId);
  const stored = readStorage(storageKey);
  if (!stored) return null;
  try {
    const decoded: unknown = JSON.parse(stored);
    if (isDisplaySnapshot(decoded) && decoded.displayId === displayId)
      return decoded as Snapshot;
  } catch {
    // Damaged data is removed below, like data from another version.
  }
  removeStorage(storageKey);
  return null;
}

/** Combines new responses with the previous snapshot, which fills any gaps. */
export function buildSnapshot(
  { values, successes, outcomes }: SnapshotResponses,
  context: SnapshotContext,
): Snapshot {
  const { previous, now, today, enabledSections } = context;
  const latest = <Value>(key: string, fallback: Value) =>
    values.has(key) ? (values.get(key) as Value) : fallback;
  const weeks = calendarWeekKeys(new Set(enabledSections), today);
  const newEvents = calendarEvents(values, weeks, context);
  const results = [...outcomes];
  if (weeks.length)
    results.push({ resource: "events", succeeded: newEvents !== null });

  const availability = { ...previous?.availability };
  for (const { resource, succeeded } of results) {
    const fallback = previous?.resourceUpdatedAt[resource]
      ? "stale"
      : "unavailable";
    availability[resource] = succeeded ? "available" : fallback;
  }
  const updated = [...successes];
  if (context.homeUpdated) updated.push("home");
  if (newEvents) updated.push("events");
  const resourceUpdatedAt = {
    ...previous?.resourceUpdatedAt,
    ...Object.fromEntries(updated.map((key) => [key, now.toISOString()])),
  };

  return {
    schemaVersion: 2,
    displayId: context.displayId,
    householdName: context.householdName,
    events: newEvents ?? previous?.events ?? [],
    chores: latest("chores", choresStillDue(previous, today)),
    meals: latest("meals", previous?.meals ?? []),
    weather: latest("weather", previous?.weather),
    departures: latest("departures", previous?.departures),
    bins: latest("bins", previous?.bins),
    commute: latest("trains", previous?.commute),
    people: latest("people", previous?.people ?? []),
    enabledSections,
    timezone: context.timezone,
    resourceUpdatedAt,
    availability,
  };
}

function choresStillDue(previous: Snapshot | null, today: string) {
  return (previous?.chores ?? []).filter(
    (chore) =>
      chore.Status === "overdue" ||
      Boolean(chore.DueDate && chore.DueDate.slice(0, 10) <= today),
  );
}

/** The next seven days of events, or null unless every week has loaded. */
function calendarEvents(
  values: Map<string, unknown>,
  weeks: string[],
  { today, timezone }: SnapshotContext,
) {
  const responses = weeks
    .map((week) => values.get(calendarKey(week)) as CalendarResponse | null)
    .filter(
      (response) => response && response.availability?.events !== "unavailable",
    );
  if (!weeks.length || responses.length < weeks.length) return null;

  const finalDay = addDaysKey(today, 6);
  const events = new Map<string, DisplayEvent>();
  for (const event of responses.flatMap((response) => response?.events ?? [])) {
    const eventDate = eventDateKey(event, timezone);
    const isInWindow = eventDate >= today && eventDate <= finalDay;
    if (isInWindow && !events.has(event.ID)) events.set(event.ID, event);
  }
  return [...events.values()];
}
