import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { Window } from "happy-dom";
import { CalendarApp } from "@/features/display/apps/calendar-app";
import type { DisplayEvent } from "@/features/display/model/display-types";

const browser = new Window({ url: "http://localhost:3000" });
Object.assign(globalThis, {
  window: browser,
  document: browser.document,
  navigator: browser.navigator,
  HTMLElement: browser.HTMLElement,
  Element: browser.Element,
  IS_REACT_ACT_ENVIRONMENT: true,
});

const { act, cleanup, fireEvent, render, screen } =
  await import("@testing-library/react");
const originalFetch = globalThis.fetch;

afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
});

const christmas = new Date("2026-12-25T10:00:00Z");
const thisWeek = "2026-12-21";
const nextWeek = "2026-12-28";

function openCalendar(timezone = "Europe/London", clock = christmas) {
  return render(<CalendarApp token="test" timezone={timezone} clock={clock} />);
}

function calendarWith(events: DisplayEvent[]) {
  return Response.json({ events, chores: [] });
}

function serveEvents(events: DisplayEvent[]) {
  globalThis.fetch = async () => calendarWith(events);
}

/** Holds every request open, so a test chooses when each week answers. */
function holdRequests() {
  const waiting: { week: string; respond: (response: Response) => void }[] = [];
  globalThis.fetch = (input) =>
    new Promise((resolve) => {
      const url = new URL(String(input), "http://localhost");
      waiting.push({
        week: url.searchParams.get("date") ?? "",
        respond: resolve,
      });
    });
  return (week: string, response: Response) =>
    act(async () => {
      const index = waiting.findIndex((request) => request.week === week);
      assert.notEqual(index, -1, `No open request for ${week}`);
      waiting.splice(index, 1)[0].respond(response);
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
}

const lunch = {
  ID: "lunch",
  Title: "Lunch",
  StartTime: "2026-12-25T12:15:00Z",
};

/** The labels of the rows and days in which each title appears. */
function placesOf(title: string) {
  return screen.queryAllByText(title).map((element) => {
    const cell = element.closest(".week-cell");
    const cells = [...(cell?.parentElement?.children ?? [])];
    const position = cells.indexOf(cell as Element);
    const column = position % 8;
    return `${cells[position - column].textContent} ${cells[column].textContent}`;
  });
}

test("every hour of the day has a place, in time order", async () => {
  const times = {
    "00:00": "Early",
    "06:45": "Early",
    "07:59": "Early",
    "08:00": "08:00",
    "12:15": "12:00",
    "19:59": "18:00",
    "20:00": "Late",
    "20:30": "Late",
    "23:59": "Late",
  };
  const events = Object.keys(times).map((time) => ({
    ID: time,
    Title: `Event ${time}`,
    StartTime: `2026-12-25T${time}:00Z`,
  }));
  serveEvents([...events].reverse());
  openCalendar();
  await screen.findByText("Event 12:15");

  for (const [time, row] of Object.entries(times))
    assert.deepEqual(placesOf(`Event ${time}`), [`${row} Fri25`]);
  assert.deepEqual(
    screen.getAllByText(/^Event /).map((element) => element.textContent),
    events.map((event) => event.Title),
  );
});

test("rows follow the household time zone after a clock change", async () => {
  serveEvents([
    { ID: "early", Title: "Early", StartTime: "2026-03-29T05:59:00Z" },
    { ID: "first", Title: "First slot", StartTime: "2026-03-29T06:00:00Z" },
  ]);
  openCalendar("Europe/Paris", new Date("2026-03-29T10:00:00Z"));
  await screen.findByText("First slot");

  assert.deepEqual(placesOf("First slot"), ["08:00 Sun29"]);
  assert.ok(screen.getByText("07:59"));
});

test("a quiet week shows no extra rows", async () => {
  serveEvents([lunch]);
  openCalendar();
  await screen.findByText("Lunch");
  for (const label of ["All day", "Early", "Late"])
    assert.equal(screen.queryByText(label), null);
});

test("an event covers each of its days, even from an earlier week", async () => {
  serveEvents([
    {
      ID: "away",
      Title: "Away",
      StartTime: "2026-12-20T00:00:00Z",
      EndTime: "2026-12-24T00:00:00Z",
      AllDay: true,
    },
    {
      ID: "party",
      Title: "Party",
      StartTime: "2026-12-26T21:00:00Z",
      EndTime: "2026-12-27T01:00:00Z",
    },
  ]);
  openCalendar();
  await screen.findByText("Until 01:00");

  assert.deepEqual(placesOf("Away"), [
    "All day Mon21",
    "All day Tue22",
    "All day Wed23",
  ]);
  assert.deepEqual(placesOf("Party"), ["All day Sun27", "Late Sat26"]);
});

test("a new week shows loading, then an error that can be retried", async () => {
  const respond = holdRequests();
  openCalendar();
  await respond(thisWeek, calendarWith([lunch]));
  assert.ok(screen.getByText("Lunch"));

  fireEvent.click(screen.getByRole("button", { name: "Next week" }));
  assert.equal(screen.getByRole("status").textContent, "Loading…");
  assert.equal(screen.queryByText("Lunch"), null);

  await respond(nextWeek, new Response(null, { status: 503 }));
  assert.match(screen.getByRole("alert").textContent, /unavailable/);
  assert.equal(screen.queryByText("No events this week."), null);

  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  assert.ok(screen.getByRole("status"));
  await respond(nextWeek, calendarWith([]));
  assert.ok(screen.getByText("No events this week."));
  assert.equal(screen.queryByRole("alert"), null);
});

test("Today recovers from a failed week and late answers are ignored", async () => {
  const respond = holdRequests();
  openCalendar();
  await respond(thisWeek, calendarWith([lunch]));
  fireEvent.click(screen.getByRole("button", { name: "Next week" }));
  fireEvent.click(screen.getByRole("button", { name: "Today" }));

  await respond(thisWeek, calendarWith([lunch]));
  await respond(nextWeek, new Response(null, { status: 503 }));
  assert.ok(screen.getByText("Lunch"));
  assert.equal(screen.queryByRole("alert"), null);
});

test("a calendar the server could not read is not shown as empty", async () => {
  globalThis.fetch = async () =>
    Response.json({
      events: [],
      chores: [],
      availability: { events: "unavailable" },
    });
  openCalendar();
  await screen.findByRole("alert");
  assert.equal(screen.queryByText("No events this week."), null);
});
