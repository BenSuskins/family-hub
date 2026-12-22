import { hourAt } from "@/features/display/model/display-formatters";
import type {
  CommuteBoard,
  DisplayChore,
  DisplayEvent,
  DisplayInventoryArea,
  DisplayInventoryItem,
  DisplayMeal,
  DisplayShoppingItem,
  Snapshot,
  Weather,
} from "@/features/display/model/display-types";
import {
  addDaysKey,
  dayKeyAt,
  mealWindowAt,
  rankDisplayCards,
  relevantBinDate,
  relevantDepartures,
  usefulCalendarEvents,
  type DisplayCardKey,
} from "@/lib/display-logic";

const allSections = [
  "calendar",
  "meals",
  "chores",
  "weather",
  "departures",
  "trains",
  "bins",
  "shopping",
  "inventory",
];
const maxCards = 5;

export type LowInventoryItem = DisplayInventoryItem & { areaName: string };
export type CurrentWeather = Weather & {
  current: NonNullable<Weather["current"]>;
};
export type DashboardView = ReturnType<typeof dashboardView>;

type DashboardInput = {
  snapshot: Snapshot | null;
  shoppingItems: DisplayShoppingItem[] | null;
  inventoryAreas: DisplayInventoryArea[] | null;
  clock: Date;
};

/** Works out what the wall display shows at one moment, most useful card first. */
export function dashboardView(input: DashboardInput) {
  const { snapshot } = input;
  const timezone = snapshot?.timezone ?? "Europe/London";
  const sections = new Set(snapshot?.enabledSections ?? allSections);
  const weather = availableWeather(snapshot?.weather);
  const content = dashboardContent(input, timezone);
  return {
    ...content,
    timezone,
    weather: sections.has("weather") ? weather : null,
    cards: chooseCards(content, sections, weather !== null),
  };
}

function dashboardContent(input: DashboardInput, timezone: string) {
  const { snapshot, clock } = input;
  const dateKey = dayKeyAt(clock, timezone);
  const departures = relevantDepartures(
    snapshot?.departures?.items ?? [],
    clock,
  );
  return {
    ...calendarContent(snapshot, clock, timezone),
    ...mealContent(snapshot, clock, timezone),
    dateKey,
    localHour: hourAt(clock, timezone),
    chores: openChores(snapshot?.chores ?? []),
    openShoppingItems: (input.shoppingItems ?? []).filter(
      (item) => !item.purchased,
    ),
    lowInventoryItems: lowInventory(input.inventoryAreas ?? []),
    departures,
    departureMinutes: departures.length
      ? Math.round(
          (Date.parse(departures[0].leaveAt) - clock.getTime()) / 60_000,
        )
      : Infinity,
    collections: (snapshot?.bins?.collections ?? []).filter((item) =>
      relevantBinDate(item.date, dateKey),
    ),
    trainBoard: activeBoard(snapshot),
  };
}

/** The best few cards that have something to show and are switched on. */
function chooseCards(
  content: ReturnType<typeof dashboardContent>,
  sections: Set<string>,
  weatherAvailable: boolean,
) {
  const { mealWindow, collections, dateKey } = content;
  const cards: Record<DisplayCardKey, [section: string, itemCount: number]> = {
    calendar: ["calendar", content.events.length],
    "week-calendar": ["calendar", content.weekEvents.length],
    meals: ["meals", content.meals.length],
    "week-meals": ["meals", content.weekMeals.length],
    chores: ["chores", content.chores.length],
    departures: ["departures", content.departures.length],
    bins: ["bins", collections.length],
    trains: ["trains", content.trainBoard?.trains.length ?? 0],
    shopping: ["shopping", content.openShoppingItems.length],
    inventory: ["inventory", content.lowInventoryItems.length],
  };
  const hasItems = (key: DisplayCardKey) => cards[key][1] > 0;
  return rankDisplayCards({
    hour: content.localHour,
    departureSoon: content.departureMinutes <= 45,
    hasDeparture: hasItems("departures"),
    dinnerNext:
      mealWindow.label === "Today" && mealWindow.nextMeal === "dinner",
    hasCalendarEvents: hasItems("calendar"),
    hasWeekCalendarEvents: hasItems("week-calendar"),
    hasWeekMeals: hasItems("week-meals"),
    hasOpenChores: hasItems("chores"),
    binsRelevant: hasItems("bins"),
    binsTomorrow: collections.some((item) => item.date !== dateKey),
    trainsAvailable: hasItems("trains"),
    weatherAvailable,
    hasShoppingItems: hasItems("shopping"),
    hasLowInventory: hasItems("inventory"),
  })
    .filter((key) => sections.has(cards[key][0]) && hasItems(key))
    .slice(0, maxCards);
}

export function eventDateKey(event: DisplayEvent, timezone: string) {
  if (event.AllDay) return event.StartTime.slice(0, 10);
  return dayKeyAt(new Date(event.StartTime), timezone);
}

function calendarContent(
  snapshot: Snapshot | null,
  clock: Date,
  timezone: string,
) {
  const today = dayKeyAt(clock, timezone);
  const finalDay = addDaysKey(today, 6);
  const weekEvents = usefulCalendarEvents(
    snapshot?.events ?? [],
    clock,
    timezone,
  ).filter((event) => {
    const eventDate = eventDateKey(event, timezone);
    return eventDate >= today && eventDate <= finalDay;
  });
  return {
    weekEvents,
    events: weekEvents.filter(
      (event) => eventDateKey(event, timezone) === today,
    ),
  };
}

function mealContent(snapshot: Snapshot | null, clock: Date, timezone: string) {
  const today = dayKeyAt(clock, timezone);
  const finalDay = addDaysKey(today, 6);
  const mealWindow = mealWindowAt(clock, timezone);
  const planned: DisplayMeal[] = snapshot?.meals ?? [];
  return {
    mealWindow,
    meals: planned.filter((item) => item.Date === mealWindow.date),
    weekMeals: planned
      .filter((item) => item.Date >= today && item.Date <= finalDay)
      .sort(
        (first, second) =>
          first.Date.localeCompare(second.Date) ||
          first.MealType.localeCompare(second.MealType),
      ),
  };
}

function openChores(chores: DisplayChore[]) {
  return chores
    .filter((item) => item.Status === "pending" || item.Status === "overdue")
    .sort((first, second) =>
      (first.DueDate ?? "9999").localeCompare(second.DueDate ?? "9999"),
    );
}

function lowInventory(areas: DisplayInventoryArea[]): LowInventoryItem[] {
  return areas.flatMap((area) =>
    area.Items.filter((item) =>
      item.TrackingMode === "level"
        ? item.Level <= item.LowAt
        : item.Quantity <= item.LowAt,
    ).map((item) => ({ ...item, areaName: area.Name })),
  );
}

function activeBoard(snapshot: Snapshot | null): CommuteBoard | undefined {
  const commute = snapshot?.commute;
  if (commute?.status !== "available" && commute?.status !== "partial")
    return undefined;
  return commute.boards[0];
}

function availableWeather(weather: Weather | undefined): CurrentWeather | null {
  if (weather?.status !== "available" && weather?.status !== "ok") return null;
  return weather.current ? { ...weather, current: weather.current } : null;
}
