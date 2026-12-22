import {
  DisplayAccessRevoked,
  displayRequest,
} from "@/features/display/api/display-api";
import { resourceName } from "@/features/display/model/display-formatters";
import type {
  DisplayChore,
  Snapshot,
  Weather,
} from "@/features/display/model/display-types";
import { mondayKey, rollingDateKeys } from "@/lib/display-logic";

type Dashboard = {
  unavailable?: string[];
  household_date: string;
  chores_due_today_list: DisplayChore[];
  chores_overdue_list: DisplayChore[];
  weather?: Weather;
  departures?: Snapshot["departures"];
};

type SnapshotRequest = {
  key: string;
  /** The name the snapshot files this under. Two calendar weeks share one. */
  resource: string;
  response: Promise<unknown>;
};

export type SnapshotResponses = {
  values: Map<string, unknown>;
  successes: string[];
  /** Every requested resource, and whether its latest request worked. */
  outcomes: { resource: string; succeeded: boolean }[];
};

const dashboardResources = ["chores", "weather", "departures"] as const;

export function calendarWeekKeys(sections: Set<string>, today: string) {
  if (!sections.has("calendar")) return [];
  const finalDay = rollingDateKeys(today, 7).at(-1) ?? today;
  return [...new Set([mondayKey(today), mondayKey(finalDay)])];
}

export const calendarKey = (week: string) => `calendar-week-${week}`;

/** Requests everything the enabled sections need, letting each part fail alone. */
export async function requestSections(
  sections: Set<string>,
  today: string,
  token: string,
): Promise<SnapshotResponses> {
  const requests = [
    ...calendarWeekKeys(sections, today).map((week) => ({
      key: calendarKey(week),
      resource: "calendar",
      response: displayRequest(
        `/api/display/calendar?view=week&date=${week}`,
        token,
      ),
    })),
    ...dashboardRequests(sections, today, token),
    ...simpleRequests(sections, today, token),
  ];
  const results = await Promise.allSettled(
    requests.map(({ response }) => response),
  );
  const responses: SnapshotResponses = {
    values: new Map(),
    successes: [],
    outcomes: [],
  };
  for (const [index, result] of results.entries()) {
    const { key, resource } = requests[index];
    const succeeded = result.status === "fulfilled";
    responses.outcomes.push({ resource, succeeded });
    if (succeeded) {
      responses.values.set(key, result.value);
      responses.successes.push(resource);
    } else if (result.reason instanceof DisplayAccessRevoked)
      throw result.reason;
  }
  return responses;
}

function simpleRequests(
  sections: Set<string>,
  today: string,
  token: string,
): SnapshotRequest[] {
  const paths: [section: string, resource: string, path: string][] = [
    ["meals", "meals", `/api/display/meals?week=${today}`],
    ["bins", "bins", "/api/display/bin-collections"],
    ["chores", "people", "/api/display/people"],
    ["trains", "commute", "/api/display/commute"],
    ["trains", "trains", "/api/display/trains"],
  ];
  return paths
    .filter(([section]) => sections.has(section))
    .map(([, resource, path]) => ({
      key: resource,
      resource,
      response: displayRequest(path, token),
    }));
}

/** Chores, weather and departures share one dashboard request. */
function dashboardRequests(
  sections: Set<string>,
  today: string,
  token: string,
): SnapshotRequest[] {
  const enabled = dashboardResources.filter((key) => sections.has(key));
  if (!enabled.length) return [];
  const query = sections.has("departures") ? "?departures=true" : "";
  const dashboard = displayRequest<Dashboard>(
    `/api/display/dashboard${query}`,
    token,
  );
  return enabled.map((key) => ({
    key,
    resource: key,
    response: dashboard.then((day) => {
      if (day.household_date !== today || day.unavailable?.includes(key))
        throw new Error(resourceName(key));
      if (key === "chores")
        return [...day.chores_overdue_list, ...day.chores_due_today_list];
      return day[key];
    }),
  }));
}
