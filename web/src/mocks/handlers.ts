import { http, HttpResponse } from "msw";
import fixture from "../../mocks/display.json";
import { eventOverlapsDays } from "@/features/display/model/calendar-events";
import { addDaysKey, dayKeyAt } from "@/lib/display-logic";

type Fixture = Omit<typeof fixture, "shopping"> & {
  shopping: ((typeof fixture.shopping)[number] & {
    inventoryItemID?: string | null;
  })[];
};
type MockState = {
  data: Fixture;
  approved: boolean;
  autoApprove: boolean;
  challengeId: string;
  challengeNumber: number;
  clockTime: string | null;
};

const state: MockState = {
  data: structuredClone(fixture),
  approved: false,
  autoApprove: false,
  challengeId: "",
  challengeNumber: 0,
  clockTime: null,
};
const displayToken = "local-display-token";

export function setMockAutoApproval(enabled: boolean) {
  state.autoApprove = enabled;
}

export function setMockClock(time: string | null) {
  state.clockTime =
    time && /^([01]\d|2[0-3]):[0-5]\d$/.test(time) ? time : null;
}

function mockNow() {
  const now = new Date();
  if (state.clockTime) {
    const [hours, minutes] = state.clockTime.split(":").map(Number);
    now.setHours(hours, minutes, 0, 0);
  }
  return now;
}

function dateAtOffset(offset: number) {
  return addDaysKey(dayKeyAt(mockNow(), "Europe/London"), offset);
}

function timeOnDay(offset: number, hours: number, minutes: number) {
  const date = new Date(`${dateAtOffset(offset)}T12:00:00`);
  date.setHours(hours, minutes, 0, 0);
  return date.toISOString();
}

function minutesFromNow(minutes: string) {
  return new Date(mockNow().getTime() + Number(minutes) * 60_000);
}

/** Placeholders in the fixture file, so its dates always follow the clock. */
const placeholders: [RegExp, (...values: string[]) => string][] = [
  [/^\{\{today\}\}$/, () => dateAtOffset(0)],
  [/^\{\{tomorrow\}\}$/, () => dateAtOffset(1)],
  [/^\{\{now\}\}$/, () => mockNow().toISOString()],
  [
    /^\{\{hour:(\d+)\}\}$/,
    (hours) => {
      const date = mockNow();
      date.setHours(date.getHours() + Number(hours), 0, 0, 0);
      return date.toISOString();
    },
  ],
  [/^\{\{date:(-?\d+)\}\}$/, (offset) => dateAtOffset(Number(offset))],
  [
    /^\{\{allDay:(-?\d+)\}\}$/,
    (offset) => `${dateAtOffset(Number(offset))}T00:00:00Z`,
  ],
  [
    /^\{\{dateAt:(-?\d+):([01]\d|2[0-3]):([0-5]\d)\}\}$/,
    (offset, hours, minutes) =>
      timeOnDay(Number(offset), Number(hours), Number(minutes)),
  ],
  [
    /^\{\{(today|tomorrow)At:([01]\d|2[0-3]):([0-5]\d)\}\}$/,
    (day, hours, minutes) =>
      timeOnDay(day === "today" ? 0 : 1, Number(hours), Number(minutes)),
  ],
  [/^\{\{in:(\d+)\}\}$/, (minutes) => minutesFromNow(minutes).toISOString()],
  [
    /^\{\{clock:(\d+)\}\}$/,
    (minutes) =>
      new Intl.DateTimeFormat("en-GB", {
        timeZone: "Europe/London",
        hour: "2-digit",
        minute: "2-digit",
        hourCycle: "h23",
      }).format(minutesFromNow(minutes)),
  ],
];

function resolvePlaceholder(value: string) {
  for (const [pattern, resolve] of placeholders) {
    const match = pattern.exec(value);
    if (match) return resolve(...match.slice(1));
  }
  return value;
}

function resolveFixture(value: unknown): unknown {
  if (typeof value === "string") return resolvePlaceholder(value);
  if (Array.isArray(value)) return value.map(resolveFixture);
  if (value && typeof value === "object")
    return Object.fromEntries(
      Object.entries(value).map(([key, child]) => [key, resolveFixture(child)]),
    );
  return value;
}

function calendarWeek(date: string) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) return null;
  const selected = new Date(`${date}T12:00:00Z`);
  if (Number.isNaN(selected.getTime())) return null;
  const mondayOffset = (selected.getUTCDay() + 6) % 7;
  const start = dateAtOffsetFrom(date, -mondayOffset);
  const end = dateAtOffsetFrom(start, 7);
  return { start, end };
}

function calendarYear(value: string) {
  if (!/^\d{4}$/.test(value)) return null;
  return { start: `${value}-01-01`, end: `${Number(value) + 1}-01-01` };
}

function dateAtOffsetFrom(date: string, offset: number) {
  const [year, month, day] = date.split("-").map(Number);
  return new Date(Date.UTC(year, month - 1, day + offset))
    .toISOString()
    .slice(0, 10);
}

function json(value: unknown, status = 200) {
  return HttpResponse.json(value as never, {
    status,
    headers: { "Cache-Control": "no-store" },
  });
}

function isDisplayRequest(request: Request) {
  return request.headers.get("authorization") === `Bearer ${displayToken}`;
}

const prototypeEventIds = new Set([
  "event-school-dropoff",
  "event-library",
  "event-football",
  "event-thursday-swim",
  "event-pizza",
  "event-early-train",
  "event-late-film",
  "event-grandparents",
]);

function mockCalendar(
  view: string | null,
  period: { start: string; end: string },
) {
  const calendar = resolveFixture(state.data.calendar) as Fixture["calendar"];
  const inPeriod = (value: string) =>
    value >= period.start && value < period.end;
  const today = dateAtOffset(0);
  const covers = (
    event: Fixture["calendar"]["events"][number],
    firstDay: string,
    lastDay: string,
  ) => eventOverlapsDays(event, firstDay, lastDay, "Europe/London");
  const inView = (event: Fixture["calendar"]["events"][number]) => {
    if (view === "week") return prototypeEventIds.has(event.ID);
    return view !== "dashboard" || covers(event, today, today);
  };
  return {
    ...calendar,
    events: calendar.events.filter(
      (event) =>
        inView(event) &&
        covers(event, period.start, dateAtOffsetFrom(period.end, -1)),
    ),
    chores: calendar.chores.filter(
      (chore) => !chore.DueDate || inPeriod(chore.DueDate),
    ),
    meals: calendar.meals.filter((meal) => inPeriod(meal.Date)),
  };
}

function mockDashboard(chores: Fixture["calendar"]["chores"]) {
  const today = dateAtOffset(0);
  return {
    household_date: today,
    chores_due_today_list: chores.filter(
      (item) =>
        item.Status === "pending" &&
        (!item.DueDate || item.DueDate.slice(0, 10) === today),
    ),
    chores_overdue_list: chores.filter((item) => item.Status === "overdue"),
    weather: resolveFixture(state.data.weather),
    departures: resolveFixture(state.data.departures),
  };
}

function mockMeals(query: URLSearchParams) {
  const start = query.get("week") ?? dateAtOffset(0);
  if (!/^\d{4}-\d{2}-\d{2}$/.test(start))
    return json({ error: "Invalid week format, use YYYY-MM-DD." }, 400);
  const end = dateAtOffsetFrom(start, 7);
  const { meals } = resolveFixture(state.data.calendar) as Fixture["calendar"];
  return json(meals.filter((meal) => meal.Date >= start && meal.Date < end));
}

function mockResource(resource: string, query: URLSearchParams) {
  const data = state.data;
  const view = resource === "calendar" ? query.get("view") : null;
  const period =
    view === "year"
      ? calendarYear(query.get("year") ?? dateAtOffset(0).slice(0, 4))
      : calendarWeek(query.get("date") ?? dateAtOffset(0));
  if (!period) return json({ error: "Invalid calendar period." }, 400);
  if (resource === "meals") return mockMeals(query);
  const calendar = mockCalendar(view, period);
  const resources: Record<string, unknown> = {
    dashboard: mockDashboard(calendar.chores),
    settings: data.settings,
    "home-info": data.home,
    people: data.people,
    calendar,
    chores: resolveFixture(data.calendar.chores),
    weather: resolveFixture(data.weather),
    departures: resolveFixture(data.departures),
    "bin-collections": resolveFixture(data.bins),
    commute: resolveFixture(data.commute),
    trains: resolveFixture(data.commute),
    shopping: data.shopping,
    inventory: data.inventory,
    recipes: data.recipes,
    scratchpad: data.scratchpad,
  };
  return resource in resources
    ? json(resources[resource])
    : json({ error: "Mock route not found." }, 404);
}

export const handlers = [
  http.get("*/api/local-mocks/clock", () =>
    json({ now: mockNow().toISOString(), time: state.clockTime }),
  ),
  http.post("*/api/local-mocks/clock", async ({ request }) => {
    const body = (await request.json()) as { time?: string | null };
    if (
      body.time !== null &&
      (typeof body.time !== "string" ||
        !/^([01]\d|2[0-3]):[0-5]\d$/.test(body.time))
    ) {
      return json({ error: "Use a 24-hour time such as 07:30." }, 400);
    }
    setMockClock(body.time ?? null);
    return json({ now: mockNow().toISOString(), time: state.clockTime });
  }),
  http.post("*/api/local-mocks/reset", () => {
    state.data = structuredClone(fixture);
    state.approved = false;
    state.autoApprove = false;
    state.challengeId = "";
    state.challengeNumber = 0;
    state.clockTime = null;
    return json({ reset: true });
  }),
  http.post("*/api/local-mocks/pairing/approve", () => {
    if (!state.challengeId)
      return json({ error: "Create a display pairing code first." }, 409);
    state.approved = true;
    return json({ approved: true });
  }),
  http.post("*/api/display-pairing/challenges", () => {
    state.challengeNumber += 1;
    state.challengeId = `local-challenge-${state.challengeNumber}`;
    state.approved = state.autoApprove;
    return json({
      challengeId: state.challengeId,
      pairingCode: "123456",
      expiresAt: new Date(Date.now() + 300_000).toISOString(),
    });
  }),
  http.post(
    "*/api/display-pairing/challenges/:challengeId/claim",
    async ({ params, request }) => {
      const body = (await request.json()) as { pairingCode?: string };
      if (
        params.challengeId !== state.challengeId ||
        body.pairingCode !== "123456"
      )
        return json({ error: "Pairing code is invalid." }, 400);
      if (!state.approved)
        return json({ error: "Waiting for local approval." }, 409);
      return json({ token: displayToken });
    },
  ),
  http.get("*/api/display/:resource", ({ params, request }) => {
    if (!isDisplayRequest(request))
      return json({ error: "Display token is invalid." }, 401);
    return mockResource(
      String(params.resource ?? ""),
      new URL(request.url).searchParams,
    );
  }),
  http.get("*/api/display/recipes/:recipeId", ({ params, request }) => {
    if (!isDisplayRequest(request))
      return json({ error: "Display token is invalid." }, 401);
    const recipes = state.data.recipeDetails as Record<string, unknown>;
    const recipeId = String(params.recipeId ?? "");
    return recipeId in recipes
      ? json(recipes[recipeId])
      : json({ error: "Recipe not found." }, 404);
  }),
  http.put("*/api/display/scratchpad", async ({ request }) => {
    if (!isDisplayRequest(request))
      return json({ error: "Display token is invalid." }, 401);
    state.data.scratchpad =
      (await request.json()) as typeof state.data.scratchpad;
    return json(state.data.scratchpad);
  }),
  http.post("*/api/display/meals", async ({ request }) => {
    if (!isDisplayRequest(request))
      return json({ error: "Display token is invalid." }, 401);
    const body = (await request.json()) as {
      date: string;
      mealType: string;
      name: string;
      recipeID?: string;
    };
    const meals = state.data.calendar.meals as {
      Date: string;
      MealType: string;
      Name: string;
      RecipeID?: string;
    }[];
    const templateDate =
      body.date === dateAtOffset(0) ? "{{today}}" : "{{tomorrow}}";
    const index = meals.findIndex(
      (meal) =>
        (meal.Date === body.date || meal.Date === templateDate) &&
        meal.MealType === body.mealType,
    );
    const saved = {
      Date: body.date,
      MealType: body.mealType,
      Name: body.name,
      ...(body.recipeID ? { RecipeID: body.recipeID } : {}),
    };
    if (index >= 0) meals[index] = saved;
    else meals.push(saved);
    return json(saved);
  }),
  http.post(
    "*/api/display/chores/:choreId/complete",
    async ({ params, request }) => {
      if (!isDisplayRequest(request))
        return json({ error: "Display token is invalid." }, 401);
      const body = (await request.json()) as { userID?: string };
      const chore = state.data.calendar.chores.find(
        (item) => item.ID === params.choreId,
      );
      if (!chore || !body.userID)
        return json({ error: "Chore or household member not found." }, 404);
      chore.Status = "completed";
      chore.AssignedToUserID = body.userID;
      return new HttpResponse(null, { status: 204 });
    },
  ),
  http.patch(
    "*/api/display/shopping/items/:itemId",
    async ({ params, request }) => {
      if (!isDisplayRequest(request))
        return json({ error: "Display token is invalid." }, 401);
      const item = state.data.shopping.find(
        (value) => value.id === params.itemId,
      );
      if (!item) return json({ error: "Shopping item not found." }, 404);
      const body = (await request.json()) as { purchased?: boolean };
      item.purchased = Boolean(body.purchased);
      item.version += 1;
      return json(item);
    },
  ),
  http.post("*/api/display/shopping/items", async ({ request }) => {
    if (!isDisplayRequest(request))
      return json({ error: "Display token is invalid." }, 401);
    const body = (await request.json()) as {
      name?: string;
      inventoryItemID?: string;
    };
    if (!body.name?.trim())
      return json({ error: "Item name is required." }, 400);
    if (body.inventoryItemID) {
      if (
        !state.data.inventory.some((area) =>
          area.Items.some((item) => item.ID === body.inventoryItemID),
        )
      )
        return json({ error: "Inventory item not found." }, 404);
      const existing = state.data.shopping.find(
        (item) =>
          !item.purchased && item.inventoryItemID === body.inventoryItemID,
      );
      if (existing) return json(existing, 201);
    }
    const item = {
      inventoryItemID: body.inventoryItemID ?? null,
      id: `shopping-local-${Date.now()}`,
      name: body.name.trim(),
      purchased: false,
      version: 1,
    };
    state.data.shopping.push(item);
    return json(item, 201);
  }),
  http.put(
    "*/api/display/inventory/items/:itemId/stock",
    async ({ params, request }) => {
      if (!isDisplayRequest(request))
        return json({ error: "Display token is invalid." }, 401);
      const item = state.data.inventory
        .flatMap((area) => area.Items)
        .find((value) => value.ID === params.itemId);
      if (!item) return json({ error: "Inventory item not found." }, 404);
      const body = (await request.json()) as {
        quantityDelta?: number;
        level?: number;
      };
      if (item.TrackingMode === "level" && body.level !== undefined)
        item.Level = Math.max(0, Math.min(100, body.level));
      if (item.TrackingMode !== "level" && body.quantityDelta !== undefined)
        item.Quantity = Math.max(0, item.Quantity + body.quantityDelta);
      return json(item);
    },
  ),
];
