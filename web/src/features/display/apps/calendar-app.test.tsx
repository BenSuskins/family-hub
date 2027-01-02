import assert from "node:assert/strict";
import { test } from "node:test";
import { act, fireEvent, render, screen } from "@/test/browser";
import { CalendarApp } from "@/features/display/apps/calendar-app";
import type { DisplayEvent } from "@/features/display/model/display-types";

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

/** The bars in a month's row, as title, first day, last day and lane. */
function yearBars(month: string) {
  const row = screen.getByText(month).closest(".year-row");
  return [...(row?.querySelectorAll<HTMLElement>(".year-event") ?? [])].map(
    (bar) => {
      const [start, end] = bar.style.gridColumn.split(" / ").map(Number);
      return [bar.textContent, start - 1, end - 2, Number(bar.style.gridRow)];
    },
  );
}

test("Year draws events across the days they cover", async () => {
  const requests: string[] = [];
  globalThis.fetch = async (input) => {
    requests.push(new URL(String(input), "http://localhost").search);
    return calendarWith([
      lunch,
      { ...lunch, ID: "tea", Title: "Tea", StartTime: "2026-12-25T16:00:00Z" },
      {
        ID: "guests",
        Title: "Guests",
        StartTime: "2026-11-29T00:00:00Z",
        EndTime: "2026-12-03T00:00:00Z",
        AllDay: true,
      },
      {
        ID: "trip",
        Title: "Trip",
        StartTime: "2026-12-24T00:00:00Z",
        EndTime: "2027-01-03T00:00:00Z",
        AllDay: true,
      },
    ]);
  };
  openCalendar();
  fireEvent.click(screen.getByRole("button", { name: "Year" }));
  const week = await screen.findByRole("button", {
    name: "Week of 21 December, 3 events",
  });

  assert.equal(requests.at(-1), "?view=year&year=2026");
  assert.deepEqual(yearBars("Nov"), [["Guests", 29, 30, 2]]);
  assert.deepEqual(yearBars("Dec"), [
    ["Trip", 24, 31, 2],
    ["Guests", 1, 2, 2],
    ["Lunch", 25, 25, 3],
  ]);
  // Tea finds no free lane on the 25th, a Friday.
  assert.equal(week.textContent, "MTWTF+1SS");
  assert.equal(week.querySelector(".is-today")?.textContent, "F+1");
});

test("Year has every day of each month, in its own column", async () => {
  serveEvents([]);
  openCalendar("Europe/London", new Date("2028-02-29T12:00:00Z"));
  fireEvent.click(screen.getByRole("button", { name: "Year" }));
  await screen.findByText("No events this year.");
  const rows = [...document.querySelectorAll(".year-row:not(.year-header)")];
  assert.deepEqual(
    rows.map((row) => row.querySelectorAll(".year-day").length),
    [31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31],
  );
  const lastWeek = screen.getByRole("button", { name: /^Week of 28 February/ });
  assert.equal(lastWeek.style.gridColumn, "29 / span 2");
  assert.equal(lastWeek.getAttribute("aria-current"), "date");
});

test("Year pages by year, and a day opens its week", async () => {
  serveEvents([]);
  openCalendar();
  fireEvent.click(screen.getByRole("button", { name: "Year" }));
  await screen.findByText("No events this year.");
  assert.ok(
    screen.getByRole("button", { name: "Today" }).hasAttribute("disabled"),
  );
  fireEvent.click(screen.getByRole("button", { name: /^Week of 17 August/ }));
  assert.ok(screen.getByText("17 August – 23 August"));

  fireEvent.click(screen.getByRole("button", { name: "Year" }));
  fireEvent.click(screen.getByRole("button", { name: "Next year" }));
  assert.ok(screen.getByText("2027"));
  assert.equal(document.querySelector(".is-today"), null);
  fireEvent.click(screen.getByRole("button", { name: /^Week of 1 January/ }));
  assert.ok(screen.getByText("28 December 2026 – 3 January 2027"));

  // That week starts in 2026, but the day that opened it is in 2027.
  fireEvent.click(screen.getByRole("button", { name: "Year" }));
  assert.ok(screen.getByText("2027"));
  fireEvent.click(screen.getByRole("button", { name: "Today" }));
  assert.ok(screen.getByText("2026"));
  await screen.findByText("No events this year.");
});

test("opens full details for a timed event and returns focus to its week", async () => {
  serveEvents([
    {
      ...lunch,
      EndTime: "2026-12-25T13:45:00Z",
      Location: "The Riverside restaurant",
    },
  ]);
  openCalendar();
  const tile = await screen.findByRole("button", {
    name: "Lunch, 25 December, 12:15",
  });
  fireEvent.click(tile);
  assert.ok(screen.getByRole("heading", { name: "Lunch" }));
  assert.ok(screen.getByText("Friday 25 December"));
  assert.ok(screen.getByText("12:15–13:45"));
  assert.ok(screen.getByText("The Riverside restaurant"));
  const back = screen.getByRole("button", { name: "Back to week" });
  assert.equal(document.activeElement, back);
  fireEvent.click(back);
  assert.equal(document.activeElement, tile);
  assert.equal(screen.queryByRole("heading", { name: "Lunch" }), null);
});

test("an overnight tile reports the actual start and end dates, including midnight", async () => {
  serveEvents([
    {
      ID: "overnight",
      Title: "Late train",
      StartTime: "2026-12-25T22:00:00Z",
      EndTime: "2026-12-26T00:00:00Z",
      Location: "Station",
    },
  ]);
  openCalendar();
  fireEvent.click(
    await screen.findByRole("button", {
      name: "Late train, 25 December, 22:00",
    }),
  );
  assert.ok(screen.getByText("Friday 25 December – Saturday 26 December"));
  assert.ok(screen.getByText("22:00–00:00"));
});

test("a multi-day event shows the full all-day span from any of its tiles", async () => {
  serveEvents([
    {
      ID: "trip",
      Title: "Family trip",
      AllDay: true,
      StartTime: "2026-12-23T00:00:00Z",
      EndTime: "2026-12-26T00:00:00Z",
      Location: "Cambridge",
    },
  ]);
  openCalendar();
  fireEvent.click(
    await screen.findByRole("button", {
      name: "Family trip, 25 December, All day",
    }),
  );
  assert.ok(screen.getByText("Wednesday 23 December – Friday 25 December"));
  assert.ok(screen.getByText("Cambridge"));
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Next week" }));
  });
  assert.equal(screen.queryByRole("button", { name: "Back to week" }), null);
});

test("week headings identify today and dates across years", async () => {
  serveEvents([]);
  openCalendar("Europe/London", new Date("2027-01-01T12:00:00Z"));
  await screen.findByText("No events this week.");
  assert.ok(screen.getByText("28 December 2026 – 3 January 2027"));
  const current = document.querySelector('[aria-current="date"]');
  assert.equal(current?.textContent, "Fri1");
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: "Next week" }));
    await new Promise((resolve) => setTimeout(resolve, 0));
  });
  assert.ok(screen.getByText("4 January – 10 January"));
  assert.equal(document.querySelector('[aria-current="date"]'), null);
});
